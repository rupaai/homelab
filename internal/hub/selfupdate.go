package hub

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/rupaai/homelab/internal/core"
	"github.com/rupaai/homelab/internal/state"
)

// How Homelab updates itself: two Homelab-wide settings, and a background loop that
// checks GitHub and, when asked to, installs a newer Homelab.
const (
	settingAutoUpdate  = "selfupdate.auto"
	settingUpdateEvery = "selfupdate.minutes"
	// DefaultUpdateMinutes is how often Homelab checks for a newer version unless told otherwise.
	DefaultUpdateMinutes = 10
	MinUpdateMinutes     = 1
	MaxUpdateMinutes     = 1440
)

// UpdateSettings is how Homelab updates itself.
type UpdateSettings struct {
	// Auto installs a newer Homelab without anyone pressing Update.
	Auto bool `json:"auto"`
	// Minutes is how often Homelab checks for a newer version.
	Minutes int `json:"minutes"`
	// Note says why the last check didn't install a newer version, when it matters.
	Note string `json:"note,omitempty"`
}

// updateNote is the last thing the update loop had to say.
type updateNote struct {
	mu   sync.Mutex
	text string
}

func (n *updateNote) set(t string) { n.mu.Lock(); n.text = t; n.mu.Unlock() }
func (n *updateNote) get() string  { n.mu.Lock(); defer n.mu.Unlock(); return n.text }

// UpdateSettings reads how Homelab updates itself.
func (h *Hub) UpdateSettings(ctx context.Context) (UpdateSettings, error) {
	s := UpdateSettings{Minutes: DefaultUpdateMinutes, Note: h.updateNote.get()}
	if v, ok, err := h.store.Setting(ctx, settingAutoUpdate); err != nil {
		return s, err
	} else if ok {
		s.Auto = v == "1"
	}
	if v, ok, err := h.store.Setting(ctx, settingUpdateEvery); err != nil {
		return s, err
	} else if ok {
		if n, err := strconv.Atoi(v); err == nil && n >= MinUpdateMinutes && n <= MaxUpdateMinutes {
			s.Minutes = n
		}
	}
	return s, nil
}

// SetUpdateSettings changes how Homelab updates itself. It takes effect at once: the
// background loop checks again right away.
func (h *Hub) SetUpdateSettings(ctx context.Context, auto bool, minutes int, by core.Viewer) (UpdateSettings, error) {
	if h.ad.Updater == nil {
		return UpdateSettings{}, userErr("This Homelab doesn't update itself.")
	}
	if minutes < MinUpdateMinutes || minutes > MaxUpdateMinutes {
		return UpdateSettings{}, userErr("Check every %d to %d minutes.", MinUpdateMinutes, MaxUpdateMinutes)
	}
	old, err := h.UpdateSettings(ctx)
	if err != nil {
		return old, err
	}
	on := "0"
	if auto {
		on = "1"
	}
	if err := h.store.SetSetting(ctx, settingAutoUpdate, on); err != nil {
		return old, err
	}
	if err := h.store.SetSetting(ctx, settingUpdateEvery, strconv.Itoa(minutes)); err != nil {
		return old, err
	}
	if old.Auto != auto || old.Minutes != minutes {
		detail := "Changed how Homelab updates itself: "
		if auto {
			detail += "on, checking every " + strconv.Itoa(minutes) + " minutes"
		} else {
			detail += "off, checking every " + strconv.Itoa(minutes) + " minutes"
		}
		h.logEvent(ctx, state.Event{Actor: by.Label(), Action: "homelab.update-settings", Detail: detail})
	}
	select {
	case h.updateKick <- struct{}{}:
	default:
	}
	return h.UpdateSettings(ctx)
}

// updateUnit is the length of one "minute" of the setting (shortened in tests).
func (h *Hub) updateUnit() time.Duration {
	if h.cfg.UpdateUnit > 0 {
		return h.cfg.UpdateUnit
	}
	return time.Minute
}

// updateLoop checks for a newer Homelab, and installs it when allowed, every chosen
// number of minutes. It reads the setting again each round, so a change needs no restart.
func (h *Hub) updateLoop(ctx context.Context) {
	for {
		h.CheckSelfUpdate(ctx)
		minutes := DefaultUpdateMinutes
		if s, err := h.UpdateSettings(ctx); err == nil {
			minutes = s.Minutes
		}
		t := time.NewTimer(time.Duration(minutes) * h.updateUnit())
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-h.updateKick:
			t.Stop()
		case <-t.C:
		}
	}
}

// CheckSelfUpdate is one round: ask GitHub now (never trusting an old answer), and when
// "Update by itself" is on and a newer version exists, install it the same way the Update
// button does. A round installs at most once; a failing install waits for the next round.
func (h *Hub) CheckSelfUpdate(ctx context.Context) {
	if h.ad.Updater == nil {
		return
	}
	set, err := h.UpdateSettings(ctx)
	if err != nil {
		h.log.Warn("update settings", "err", err)
		return
	}
	st, err := h.ad.Updater.Status(ctx, true)
	if err != nil {
		h.updateNote.set("Couldn't check for a new version: " + err.Error())
		return
	}
	h.updateNote.set("")
	if !st.Managed || !set.Auto || !st.Available {
		return
	}
	switch {
	case st.Testing != nil:
		h.updateNote.set("Not updating by itself while a test version runs.")
		return
	case st.Updating:
		h.updateNote.set("Not updating by itself while an update is being installed or checked.")
		return
	case st.FailedVersion != "" && st.FailedVersion == st.Latest:
		h.updateNote.set("Not installing " + st.Latest + " again: it didn't stay up last time. Waiting for a newer version.")
		return
	}
	if err := h.refuseIfBusy(); err != nil {
		h.updateNote.set("Waiting to update by itself: " + err.Error())
		return
	}
	version, err := h.ad.Updater.Apply(ctx)
	if err != nil {
		h.log.Warn("Homelab couldn't update itself", "err", err)
		h.updateNote.set("Homelab couldn't update itself: " + err.Error())
		return
	}
	h.logEvent(ctx, state.Event{Actor: core.ActorHomelab, Action: "homelab.update", Detail: "Homelab updated itself to " + version})
}
