package hub

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rupaai/homelab/internal/core"
	"github.com/rupaai/homelab/internal/state"
)

// straightRig adds the app, puts it on straight-to-prod with the given wait and freezes
// the clock. Prod secrets are set.
func straightRig(t *testing.T, minutes int) *rig {
	t.Helper()
	ctx := context.Background()
	r := newRig(t)
	r.advance(time.Second)
	r.src.Push(repo, "main", "aaaaaaa1", "first", []byte(manifestDoc))
	if _, err := r.hub.AddApp(ctx, repo, "", owner); err != nil {
		t.Fatal(err)
	}
	r.sec.Set("movies", core.Prod, "TMDB_API_KEY", "k", "t")
	if _, err := r.hub.SetPromotion(ctx, "movies", core.PromotionStraightToProd, &minutes, owner); err != nil {
		t.Fatal(err)
	}
	return r
}

// pushAt is push with a build that finished at the given time.
func (r *rig) pushAt(sha string, finished time.Time) {
	r.push(sha)
	r.build.Set(repo, core.Build{Commit: sha, Status: core.BuildPassed, URL: "https://ci/" + sha, Finished: finished})
}

func TestStraightToProdWaitsThenDeploysToProdAndSkipsDev(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 10)
	r.pushAt("aaaaaaa1", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "" || r.running(core.Dev) != "" {
		t.Fatalf("deployed too early: prod %q dev %q", r.running(core.Prod), r.running(core.Dev))
	}
	if a := r.auto(); a == nil || a.State != "waiting" || a.At == nil || !strings.Contains(a.Detail, "goes live in prod after the 10 minute wait") {
		t.Fatalf("auto = %+v", a)
	}
	r.advance(9 * time.Minute)
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "" {
		t.Fatal("deployed before the wait was over")
	}
	r.advance(2 * time.Minute)
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "aaaaaaa1" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
	if r.running(core.Dev) != "" {
		t.Fatalf("dev runs %q, it should be skipped", r.running(core.Dev))
	}
	if ev := r.events("promote.started"); len(ev) != 1 || !strings.HasPrefix(ev[0], "homelab: New build aaaaaaa went straight to prod") {
		t.Fatalf("events = %v", ev)
	}
	if e, _ := r.store.Env(ctx, "movies", core.Prod); e.LastBuild != "aaaaaaa1" {
		t.Fatalf("prod last build %q", e.LastBuild)
	}
	// Not deployed twice.
	r.advance(time.Hour)
	r.hub.CheckBuilds(ctx)
	r.settle()
	if ev := r.events("promote.started"); len(ev) != 1 {
		t.Fatalf("deployed again: %v", ev)
	}
	if a := r.auto(); a.State != "done" || !strings.Contains(a.Detail, "Prod already runs") {
		t.Fatalf("auto = %+v", a)
	}
}

func TestStraightToProdZeroMinutesIsRightAway(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 0)
	r.pushAt("aaaaaaa1", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "aaaaaaa1" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
}

func TestStraightToProdUsesTheBuildsFinishTime(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 5)
	// The build finished 6 minutes ago, so the wait is already over, even right after a restart.
	r.pushAt("aaaaaaa1", r.now().Add(-6*time.Minute))
	r.open()
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "aaaaaaa1" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
}

func TestStraightToProdWithoutAFinishTimeWaitsFromFirstSeen(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 5)
	r.push("aaaaaaa1") // no finish time
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "" {
		t.Fatal("deployed too early")
	}
	r.advance(6 * time.Minute)
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "aaaaaaa1" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
}

func TestStraightToProdRespectsHoldsAndMissingSecrets(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 0)
	if err := r.store.AddHold(ctx, "movies", "aaaaaaa1", "Looks wrong."); err != nil {
		t.Fatal(err)
	}
	r.pushAt("aaaaaaa1", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "" {
		t.Fatal("a held build was deployed")
	}
	if a := r.auto(); a.State != "held" || !strings.Contains(a.Detail, "Looks wrong.") {
		t.Fatalf("auto = %+v", a)
	}

	r.sec.Delete("movies", core.Prod, "TMDB_API_KEY")
	r.pushAt("bbbbbbb2", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "" {
		t.Fatal("deployed without prod secrets")
	}
	if a := r.auto(); a.State != "blocked" || a.Detail != "Set TMDB_API_KEY for prod first." {
		t.Fatalf("auto = %+v", a)
	}
	// Once the secret is set, the same build goes out on the next round.
	r.sec.Set("movies", core.Prod, "TMDB_API_KEY", "k", "t")
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "bbbbbbb2" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
}

func TestStraightToProdTriesAgainWhenTheAppIsBusy(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 0)
	r.pushAt("aaaaaaa1", r.now())
	lock := r.hub.appLock("movies")
	lock.Lock()
	r.hub.CheckBuilds(ctx)
	lock.Unlock()
	if r.running(core.Prod) != "" {
		t.Fatal("deployed while busy")
	}
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "aaaaaaa1" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
}

func TestStraightToProdGetsAProdVersion(t *testing.T) {
	ctx := context.Background()
	r, _ := versionRig(t)
	if _, err := r.hub.SetPromotion(ctx, "movies", core.PromotionStraightToProd, new(int), owner); err != nil {
		t.Fatal(err)
	}
	r.pushAt("aaaaaaa1", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	prod := r.env(core.Prod)
	if prod.Version == nil || prod.Version.Version != "v0.3.0" {
		t.Fatalf("prod version: %+v", prod.Version)
	}
	if got := r.eventDetails("promote.started"); len(got) != 1 || !strings.HasPrefix(got[0], "New build v0.3.0 went straight to prod") {
		t.Fatalf("events: %v", got)
	}
}

func TestStraightToProdRollsBackWhenProdTurnsUnhealthy(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 0)
	r.pushAt("aaaaaaa1", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	r.pushAt("bbbbbbb2", r.now())
	r.hub.CheckBuilds(ctx)
	r.settle()
	if r.running(core.Prod) != "bbbbbbb2" {
		t.Fatalf("prod runs %q", r.running(core.Prod))
	}
	r.health.SetFailWhen(func(u string) bool {
		return strings.Contains(u, ":17011/") && r.running(core.Prod) == "bbbbbbb2"
	})
	r.hub.CheckHealth(ctx)
	r.hub.CheckHealth(ctx)
	r.settle()
	if got := r.running(core.Prod); got != "aaaaaaa1" {
		t.Fatalf("prod runs %q, want the previous version", got)
	}
	if ev := r.events("rollback.auto"); len(ev) != 1 {
		t.Fatalf("events = %v", ev)
	}
}

func TestProdWaitMinutesAreCheckedAndSurviveANewManifest(t *testing.T) {
	ctx := context.Background()
	r := straightRig(t, 5)
	for _, bad := range []int{-1, 1441} {
		bad := bad
		_, err := r.hub.SetPromotion(ctx, "movies", core.PromotionStraightToProd, &bad, owner)
		var ue *UserError
		if err == nil || !errors.As(err, &ue) {
			t.Fatalf("minutes %d: err = %v", bad, err)
		}
	}
	a, _ := r.store.App(ctx, "movies")
	if a.ProdWaitMinutes != 5 {
		t.Fatalf("minutes changed to %d by a bad value", a.ProdWaitMinutes)
	}
	max := 1440
	v, err := r.hub.SetPromotion(ctx, "movies", core.PromotionStraightToProd, &max, owner)
	if err != nil || v.ProdWaitMinutes != 1440 {
		t.Fatalf("set = %+v %v", v, err)
	}
	// Leaving minutes out keeps them.
	v, err = r.hub.SetPromotion(ctx, "movies", core.PromotionStraightToProd, nil, owner)
	if err != nil || v.ProdWaitMinutes != 1440 {
		t.Fatalf("set = %+v %v", v, err)
	}
	// A new homelab.yaml (here with promotion: auto) changes neither setting.
	if err := r.store.UpdateApp(ctx, "movies", "Movie Night", []byte(autoManifest)); err != nil {
		t.Fatal(err)
	}
	r.open()
	a, _ = r.store.App(ctx, "movies")
	if a.Promotion != core.PromotionStraightToProd || a.ProdWaitMinutes != 1440 {
		t.Fatalf("app = %+v", a)
	}
}

func TestNewAppsWaitFiveMinutesByDefault(t *testing.T) {
	r := newRig(t)
	a, err := r.store.AddApp(context.Background(), state.App{ID: "x", Name: "X", Repo: "a/b", Manifest: []byte("id: x"), Promotion: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := r.store.App(context.Background(), a.ID)
	if got.ProdWaitMinutes != core.DefaultProdWaitMinutes {
		t.Fatalf("default = %d", got.ProdWaitMinutes)
	}
}
