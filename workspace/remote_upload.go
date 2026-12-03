package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/yaoapp/tai-golang/pb"
	"github.com/yaoapp/tai-golang/transport"
	"github.com/yaoapp/tai-golang/types"
)

type uploadBeginResponse struct {
	UploadID  string `json:"upload_id"`
	ChunkSize int64  `json:"chunk_size"`
	Size      int64  `json:"size"`
}

type remoteUploadSession struct {
	nodeID     string
	workspace  string
	branch     string
	id         string
	chunkSize  int64
	size       int64
	chunkCount int
}

func (f *remoteBranchFS) Upload(ctx context.Context, name string, opts types.UploadOptions) (types.Uploader, error) {
	req := UploadBeginRequest{
		WorkspaceID: f.wsID, Branch: f.branch, Path: name, Size: opts.Size,
		ChunkSize: opts.ChunkSize, ChunkCount: opts.ChunkCount, Overwrite: opts.Overwrite,
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	respData, err := roundTrip(ctx, f.nodeID, KindUploadBegin, data)
	if err != nil {
		return nil, err
	}
	var resp uploadBeginResponse
	if err := json.Unmarshal(respData, &resp); err != nil {
		return nil, err
	}
	count := 0
	if resp.ChunkSize > 0 {
		count = int((resp.Size + resp.ChunkSize - 1) / resp.ChunkSize)
	}
	return &remoteUploadSession{
		nodeID: f.nodeID, workspace: f.wsID, branch: f.branch,
		id: resp.UploadID, chunkSize: resp.ChunkSize, size: resp.Size, chunkCount: count,
	}, nil
}

func (f *remoteBranchFS) ResumeUpload(ctx context.Context, uploadID string) (types.Uploader, error) {
	req := UploadSessionRequest{WorkspaceID: f.wsID, Branch: f.branch, UploadID: uploadID}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	respData, err := roundTrip(ctx, f.nodeID, KindUploadStatus, data)
	if err != nil {
		return nil, err
	}
	var status types.UploadStatus
	if err := json.Unmarshal(respData, &status); err != nil {
		return nil, err
	}
	return &remoteUploadSession{
		nodeID: f.nodeID, workspace: f.wsID, branch: f.branch,
		id: status.UploadID, chunkSize: status.ChunkSize, size: status.Size,
		chunkCount: len(status.Chunks),
	}, nil
}

func (rw *remoteWorkspace) Upload(ctx context.Context, name string, opts types.UploadOptions) (types.Uploader, error) {
	return rw.fsImpl.Upload(ctx, name, opts)
}

func (rw *remoteWorkspace) ResumeUpload(ctx context.Context, uploadID string) (types.Uploader, error) {
	return rw.fsImpl.ResumeUpload(ctx, uploadID)
}

func (s *remoteUploadSession) ID() string       { return s.id }
func (s *remoteUploadSession) ChunkSize() int64 { return s.chunkSize }

func (s *remoteUploadSession) Chunk(ctx context.Context, index int, offset, size int64, r io.Reader) error {
	if r == nil {
		return fmt.Errorf("upload: nil chunk reader")
	}
	req := UploadChunkRequest{
		WorkspaceID: s.workspace, Branch: s.branch, UploadID: s.id,
		Index: index, Offset: offset, Size: size,
	}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	conn, err := transport.PkgHeavyPick(s.nodeID)
	if err != nil {
		return fmt.Errorf("pick heavy connection: %w", err)
	}
	firstFrame := &pb.Payload{Namespace: NamespaceWorkspace, Kind: KindUploadChunk, Data: data}
	if err := writePayload(conn, firstFrame); err != nil {
		transport.PkgHeavyRemove(conn)
		return fmt.Errorf("write upload chunk header: %w", err)
	}
	if _, err := io.CopyN(conn, r, size); err != nil {
		transport.PkgHeavyRemove(conn)
		return fmt.Errorf("upload chunk copy: %w", err)
	}
	resp, err := readPayload(conn)
	if err != nil {
		transport.PkgHeavyRemove(conn)
		return fmt.Errorf("read upload chunk response: %w", err)
	}
	if resp.Kind == KindError {
		transport.PkgHeavyReturn(conn)
		var errResp ErrorResponse
		_ = json.Unmarshal(resp.Data, &errResp)
		if errResp.Code == "" {
			errResp = ErrorResponse{Code: "UPLOAD_FAILED", Message: "unknown upload error"}
		}
		return &errResp
	}
	if resp.Kind != KindUploadChunk+SuffixResult {
		transport.PkgHeavyRemove(conn)
		return fmt.Errorf("unexpected upload chunk response kind: %s", resp.Kind)
	}
	transport.PkgHeavyReturn(conn)
	return nil
}

func (s *remoteUploadSession) Status(ctx context.Context) (*types.UploadStatus, error) {
	req := UploadSessionRequest{WorkspaceID: s.workspace, Branch: s.branch, UploadID: s.id}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := roundTrip(ctx, s.nodeID, KindUploadStatus, data)
	if err != nil {
		return nil, err
	}
	var status types.UploadStatus
	if err := json.Unmarshal(resp, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func (s *remoteUploadSession) Complete(ctx context.Context, expectedSHA256 string) (*types.UploadResult, error) {
	req := UploadCompleteRequest{WorkspaceID: s.workspace, Branch: s.branch, UploadID: s.id, SHA256: expectedSHA256}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := roundTrip(ctx, s.nodeID, KindUploadComplete, data)
	if err != nil {
		return nil, err
	}
	var result types.UploadResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *remoteUploadSession) Abort(ctx context.Context) error {
	req := UploadSessionRequest{WorkspaceID: s.workspace, Branch: s.branch, UploadID: s.id}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	_, err = roundTrip(ctx, s.nodeID, KindUploadAbort, data)
	return err
}
