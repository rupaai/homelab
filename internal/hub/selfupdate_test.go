package hub

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rupaai/homelab/internal/adapters/fake"
	"github.com/rupaai/homelab/internal/core"
)

func updaterRig(t *testing.T, st core.UpdateStatus) (*rig, *fake.Updater) {
	t.Helper()
	r := newRig(t)
	up := &fake.Updater{State: st}
	r.hub.ad.Updater = up
	return r, up
}

var newer = core.UpdateStatus{Managed: true, Current: "v0.30.0", Latest: "v0.31.0", Available: true}

func eventDetails(t *testing.T, r *rig) string {
	t.Helper()
	evs, err := r.store.Events(context.Background(), "", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range evs {
		b.WriteString(e.Actor + ": " + e.Detail + "\n")
	}
	return b.String()
}

func TestSelfUpdateDefaults(t *testing.T) {
	r, _ := updaterRig(t, newer)
	s, err := r.hub.UpdateSettings(context.Background())
	if err != nil || s.Auto || s.Minutes != 10 {
		t.Fatalf("defaults = %+v, %v", s, err)
	}
}

func TestSelfUpdateInstallsANewerVersion(t *testing.T) {
	ctx := context.Background()
	r, up := updaterRig(t, newer)
	if _, err := r.hub.SetUpdateSettings(ctx, true, 5, owner); err != nil {
		t.Fatal(err)
	}
	r.hub.CheckSelfUpdate(ctx)
	if up.Applied != 1 {
		t.Fatalf("applied %d times", up.Applied)
	}
	if up.FreshChecks == 0 {
		t.Error("the round trusted an old answer")
	}
	if ev := eventDetails(t, r); !strings.Contains(ev, "homelab: Homelab updated itself to v0.31.0") {
		t.Fatalf("events:\n%s", ev)
	}
}

func TestSelfUpdateDoesNothingWhenOff(t *testing.T) {
	ctx := context.Background()
	r, up := updaterRig(t, newer)
	r.hub.CheckSelfUpdate(ctx)
	if up.Applied != 0 {
		t.Fatal("updated while off")
	}
	if up.Checks == 0 {
		t.Error("didn't even check")
	}
}

func TestSelfUpdateWaitsForATestVersion(t *testing.T) {
	ctx := context.Background()
	st := newer
	st.Testing = &core.TestRun{TestVersion: core.TestVersion{Version: "v0.31.0-pr.7", PR: 7}}
	r, up := updaterRig(t, st)
	r.hub.SetUpdateSettings(ctx, true, 10, owner)
	r.hub.CheckSelfUpdate(ctx)
	if up.Applied != 0 {
		t.Fatal("updated during a test version")
	}
	if s, _ := r.hub.UpdateSettings(ctx); !strings.Contains(s.Note, "test version") {
		t.Fatalf("note = %q", s.Note)
	}
}

func TestSelfUpdateWaitsWhileUpdating(t *testing.T) {
	ctx := context.Background()
	st := newer
	st.Updating = true
	r, up := updaterRig(t, st)
	r.hub.SetUpdateSettings(ctx, true, 10, owner)
	r.hub.CheckSelfUpdate(ctx)
	if up.Applied != 0 {
		t.Fatal("updated while an update was running")
	}
	if s, _ := r.hub.UpdateSettings(ctx); !strings.Contains(s.Note, "being installed") {
		t.Fatalf("note = %q", s.Note)
	}
}

func TestSelfUpdateSkipsAVersionThatFailed(t *testing.T) {
	ctx := context.Background()
	st := newer
	st.FailedVersion = "v0.31.0"
	r, up := updaterRig(t, st)
	r.hub.SetUpdateSettings(ctx, true, 10, owner)
	r.hub.CheckSelfUpdate(ctx)
	r.hub.CheckSelfUpdate(ctx)
	if up.Applied != 0 {
		t.Fatal("installed a version that didn't stay up")
	}
	if s, _ := r.hub.UpdateSettings(ctx); !strings.Contains(s.Note, "didn't stay up") {
		t.Fatalf("note = %q", s.Note)
	}
	// A newer version is tried.
	up.State.Latest = "v0.32.0"
	r.hub.CheckSelfUpdate(ctx)
	if up.Applied != 1 {
		t.Fatalf("applied %d times after a newer version came out", up.Applied)
	}
}

func TestSelfUpdateFailureIsTriedOncePerRound(t *testing.T) {
	ctx := context.Background()
	r, up := updaterRig(t, newer)
	up.ApplyErr = errors.New("checksum")
	r.hub.SetUpdateSettings(ctx, true, 10, owner)
	r.hub.CheckSelfUpdate(ctx)
	if s, _ := r.hub.UpdateSettings(ctx); !strings.Contains(s.Note, "couldn't update itself: checksum") {
		t.Fatalf("note = %q", s.Note)
	}
	if strings.Contains(eventDetails(t, r), "updated itself") {
		t.Error("logged a success for a failed install")
	}
}

func TestUpdateMinutesAreChecked(t *testing.T) {
	ctx := context.Background()
	r, _ := updaterRig(t, newer)
	for _, m := range []int{0, -3, 1441} {
		if _, err := r.hub.SetUpdateSettings(ctx, true, m, owner); err == nil || !strings.Contains(err.Error(), "1 to 1440") {
			t.Errorf("%d minutes: %v", m, err)
		}
	}
	for _, m := range []int{1, 1440} {
		if s, err := r.hub.SetUpdateSettings(ctx, false, m, owner); err != nil || s.Minutes != m {
			t.Errorf("%d minutes: %+v, %v", m, s, err)
		}
	}
	// The settings survive a restart.
	r.open()
	r.hub.ad.Updater = &fake.Updater{}
	if s, _ := r.hub.UpdateSettings(ctx); s.Minutes != 1440 || s.Auto {
		t.Fatalf("after restart: %+v", s)
	}
}

func TestSelfUpdateWithoutUpdater(t *testing.T) {
	r := newRig(t)
	if _, err := r.hub.SetUpdateSettings(context.Background(), true, 5, owner); err == nil {
		t.Fatal("changed a setting that does nothing here")
	}
	r.hub.CheckSelfUpdate(context.Background()) // must not crash
}

func TestUpdateLoopUsesTheChosenMinutes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, up := updaterRig(t, newer)
	r.hub.cfg.UpdateUnit = 20 * time.Millisecond
	if _, err := r.hub.SetUpdateSettings(ctx, false, 2, owner); err != nil {
		t.Fatal(err)
	}
	go r.hub.updateLoop(ctx)
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if ok() {
				return
			}
		}
		t.Fatal(what)
	}
	count := func() int { return upChecks(up) }
	waitFor("no first check", func() bool { return count() >= 1 })
	// Every round asks GitHub now, whatever any cache says.
	waitFor("no second check", func() bool { return count() >= 3 })
	if upFresh(up) != count() {
		t.Error("a round trusted the cache")
	}
	// Changing the minutes works without a restart: the loop wakes up and uses them.
	before := count()
	if _, err := r.hub.SetUpdateSettings(ctx, false, 1440, owner); err != nil {
		t.Fatal(err)
	}
	waitFor("no check after the change", func() bool { return count() > before })
	settled := count()
	time.Sleep(200 * time.Millisecond) // many 20ms units, far less than 1440 of them
	if count() != settled {
		t.Error("kept checking at the old pace")
	}
}

func upChecks(u *fake.Updater) int { n, _ := u.Counts(); return n }
func upFresh(u *fake.Updater) int  { _, n := u.Counts(); return n }
