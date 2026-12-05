package session

import (
	"strings"
	"sync"
	"testing"

	"github.com/yaoapp/tai-golang/types"
)

var _ RealtimeStartedReporter = (*Session)(nil)

func TestLastRealtimeStartedBeforeStart(t *testing.T) {
	env := newH2MotionTestEnv()
	defer env.cleanup()
	if data, ok := env.session.LastRealtimeStarted(); ok || data != nil {
		t.Fatalf("before start data=%+v ok=%v", data, ok)
	}
}

func TestLastRealtimeStartedSuccessAndCopy(t *testing.T) {
	env := newH2MotionTestEnv()
	defer env.cleanup()
	env.simulateTaiRealtimeStartWithMotion(5, 6)
	if err := env.session.StartRealtime(&types.RealtimeRequest{}); err != nil {
		t.Fatal(err)
	}
	data, ok := env.session.LastRealtimeStarted()
	if !ok || data == nil {
		t.Fatal("started data not exposed")
	}
	if data.AudioChannelID != 5 || data.MotionChannelID != 6 {
		t.Fatalf("channels=%d/%d", data.AudioChannelID, data.MotionChannelID)
	}
	if !strings.Contains(string(data.Capabilities), `"audio":true`) {
		t.Fatalf("capabilities=%s", data.Capabilities)
	}
	// Returned Capabilities must be a copy.
	data.Capabilities[0] = 'X'
	again, _ := env.session.LastRealtimeStarted()
	if again.Capabilities[0] == 'X' {
		t.Fatal("capabilities slice was not copied")
	}
}

func TestLastRealtimeStartedClearedOnCleanupAndClose(t *testing.T) {
	env := newH2MotionTestEnv()
	env.simulateTaiRealtimeStartWithMotion(1, 2)
	if err := env.session.StartRealtime(&types.RealtimeRequest{}); err != nil {
		t.Fatal(err)
	}
	env.session.cleanupRealtimeLocal()
	if data, ok := env.session.LastRealtimeStarted(); ok || data != nil {
		t.Fatalf("after cleanup data=%+v ok=%v", data, ok)
	}
	env.cleanup()

	env2 := newH2MotionTestEnv()
	defer env2.cleanup()
	env2.simulateTaiRealtimeStartWithMotion(3, 4)
	if err := env2.session.StartRealtime(&types.RealtimeRequest{}); err != nil {
		t.Fatal(err)
	}
	env2.session.markClosed()
	if data, ok := env2.session.LastRealtimeStarted(); ok || data != nil {
		t.Fatalf("after close data=%+v ok=%v", data, ok)
	}
}

func TestCloneRealtimeStartedNil(t *testing.T) {
	if cloneRealtimeStarted(nil) != nil {
		t.Fatal("nil clone should stay nil")
	}
}

func TestLastRealtimeStartedClearedOnStop(t *testing.T) {
	env := newH2MotionTestEnv()
	defer env.cleanup()
	env.simulateTaiRealtimeStartWithMotion(1, 2)
	if err := env.session.StartRealtime(&types.RealtimeRequest{}); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = env.codec.ReadFrame(env.ctrl.remoteR) // consume realtime.stop
		close(done)
	}()
	if err := env.session.StopRealtime(); err != nil {
		t.Fatal(err)
	}
	<-done
	if data, ok := env.session.LastRealtimeStarted(); ok || data != nil {
		t.Fatalf("after stop data=%+v ok=%v", data, ok)
	}
}

func TestLastRealtimeStartedConcurrentRead(t *testing.T) {
	env := newH2MotionTestEnv()
	defer env.cleanup()
	env.simulateTaiRealtimeStartWithMotion(7, 8)
	if err := env.session.StartRealtime(&types.RealtimeRequest{}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if data, ok := env.session.LastRealtimeStarted(); !ok || data == nil {
					return
				}
			}
		}()
	}
	wg.Wait()
}
