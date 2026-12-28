package schedules

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/httpx"
	"github.com/0xDxTz/game-panel/internal/panel/store"
)

const (
	maxPerServer = 50
	maxSteps     = 20
	maxDelay     = 15 * 60 // seconds
	maxCommand   = 1000
	maxCron      = 200 // it is parsed again every minute
	maxKeep      = 100
)

// permissions maps a step's action to what is needed to do it by hand.
var permissions = map[string]string{
	"command": api.PermConsoleWrite,
	"power":   api.PermPower,
	"backup":  api.PermBackupsWrite,
}

// Routes registers the API.
func (s *Service) Routes(r core.Router) {
	handle := func(pattern, perm string, h func(http.ResponseWriter, *http.Request, core.Actor, core.ServerRef) error) {
		r.Handle(pattern, httpx.Handle(func(w http.ResponseWriter, req *http.Request) error {
			a, ok := core.ActorFrom(req.Context())
			if !ok {
				return httpx.Unauthorized()
			}
			server, err := s.servers.Authorize(req.Context(), a, req.PathValue("id"), perm)
			if err != nil {
				return err
			}
			return h(w, req, a, server)
		}))
	}
	record := func(req *http.Request, a core.Actor, event string, server core.ServerRef, c store.Schedule) {
		s.rec.Record(req.Context(), a, event, &server, map[string]any{"schedule_id": c.ID, "name": c.Name})
	}

	handle("GET /api/servers/{id}/schedules", api.PermSchedulesRead, func(w http.ResponseWriter, req *http.Request, _ core.Actor, server core.ServerRef) error {
		list, err := s.st.ListSchedules(req.Context(), server.ID)
		if err != nil {
			return err
		}
		out := make([]api.Schedule, len(list))
		for i, c := range list {
			out[i] = present(c)
		}
		return httpx.OK(w, out)
	})

	handle("POST /api/servers/{id}/schedules", api.PermSchedulesWrite, func(w http.ResponseWriter, req *http.Request, a core.Actor, server core.ServerRef) error {
		c, err := s.decode(req, a, server)
		if err != nil {
			return err
		}
		c.ID = store.NewID()
		if err := s.st.CreateSchedule(req.Context(), c, maxPerServer); errors.Is(err, store.ErrLimit) {
			return httpx.Conflict("A server can have at most %d schedules.", maxPerServer)
		} else if err != nil {
			return err
		}
		record(req, a, "schedule.create", server, c)
		return httpx.JSON(w, http.StatusCreated, present(c))
	})

	handle("PUT /api/servers/{id}/schedules/{sid}", api.PermSchedulesWrite, func(w http.ResponseWriter, req *http.Request, a core.Actor, server core.ServerRef) error {
		c, err := s.decode(req, a, server)
		if err != nil {
			return err
		}
		c.ID = req.PathValue("sid")
		if err := s.st.UpdateSchedule(req.Context(), c); err != nil {
			return missing(err)
		}
		if c, err = s.st.GetSchedule(req.Context(), server.ID, c.ID); err != nil {
			return missing(err)
		}
		record(req, a, "schedule.update", server, c)
		return httpx.OK(w, present(c))
	})

	handle("DELETE /api/servers/{id}/schedules/{sid}", api.PermSchedulesWrite, func(w http.ResponseWriter, req *http.Request, a core.Actor, server core.ServerRef) error {
		c, err := s.st.GetSchedule(req.Context(), server.ID, req.PathValue("sid"))
		if err != nil {
			return missing(err)
		}
		if err := s.st.DeleteSchedule(req.Context(), server.ID, c.ID); err != nil {
			return missing(err)
		}
		record(req, a, "schedule.delete", server, c)
		return httpx.NoContent(w)
	})

	handle("POST /api/servers/{id}/schedules/{sid}/run", api.PermSchedulesWrite, func(w http.ResponseWriter, req *http.Request, a core.Actor, server core.ServerRef) error {
		c, err := s.st.GetSchedule(req.Context(), server.ID, req.PathValue("sid"))
		if err != nil {
			return missing(err)
		}
		// Otherwise someone else's schedule would be a way around a missing permission.
		if err := s.allowed(req, a, server, c.Steps); err != nil {
			return err
		}
		if err := s.start(c, true); err != nil {
			return err
		}
		w.WriteHeader(http.StatusAccepted)
		return nil
	})
}

func missing(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return httpx.NotFound("Schedule")
	}
	return err
}

func present(c store.Schedule) api.Schedule {
	out := c.Schedule
	if !c.Enabled {
		return out
	}
	if t, err := parseTiming(c.Cron, c.Timezone); err == nil {
		if at := t.next(time.Now()); !at.IsZero() {
			out.NextRunAt = &at
		}
	}
	return out
}

// allowed checks that the actor could do every step by hand.
func (s *Service) allowed(req *http.Request, a core.Actor, server core.ServerRef, steps []api.ScheduleStep) error {
	checked := map[string]bool{}
	for _, step := range steps {
		perm := permissions[step.Action]
		if checked[perm] {
			continue
		}
		checked[perm] = true
		if _, err := s.servers.Authorize(req.Context(), a, server.ID, perm); err != nil {
			if e, ok := errors.AsType[*httpx.Error](err); ok && e.Status == http.StatusForbidden {
				return httpx.Forbidden("A %s step needs the %q permission, which you do not have on this server.", step.Action, perm)
			}
			return err
		}
	}
	return nil
}

// decode reads, normalises and validates a schedule. Field names of steps have
// the form "steps.0.payload".
func (s *Service) decode(req *http.Request, a core.Actor, server core.ServerRef) (store.Schedule, error) {
	var in api.SaveScheduleRequest
	if err := httpx.Decode(req, &in); err != nil {
		return store.Schedule{}, err
	}
	fields := map[string]string{}
	name, msg := httpx.CleanName(in.Name)
	if in.Name = name; msg != "" {
		fields["name"] = msg
	}
	in.Cron = strings.Join(strings.Fields(in.Cron), " ")
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	zone := in.Timezone
	if _, err := loadZone(zone); err != nil {
		fields["timezone"] = `Must be an IANA timezone such as "Asia/Jakarta".`
		zone = "UTC"
	}
	if len(in.Cron) > maxCron {
		fields["cron"] = fmt.Sprintf("Use at most %d characters.", maxCron)
	} else if t, err := parseTiming(in.Cron, zone); err != nil {
		fields["cron"] = "Not a cron expression: " + err.Error() + "."
	} else if t.next(time.Now()).IsZero() {
		fields["cron"] = "This date never comes."
	}
	if len(in.Steps) < 1 || len(in.Steps) > maxSteps {
		fields["steps"] = fmt.Sprintf("Add between 1 and %d steps.", maxSteps)
	} else {
		for i := range in.Steps {
			if field, problem := checkStep(&in.Steps[i]); problem != "" {
				fields[fmt.Sprintf("steps.%d.%s", i, field)] = problem
			}
		}
	}
	if len(fields) > 0 {
		return store.Schedule{}, httpx.Invalid("The schedule is not valid.", fields)
	}
	if err := s.allowed(req, a, server, in.Steps); err != nil {
		return store.Schedule{}, err
	}
	return store.Schedule{ServerID: server.ID, Schedule: api.Schedule{
		Name: in.Name, Cron: in.Cron, Timezone: in.Timezone, Enabled: in.Enabled, OnlyOnline: in.OnlyOnline, Steps: in.Steps,
	}}, nil
}

func checkStep(step *api.ScheduleStep) (field, problem string) {
	if step.DelaySeconds < 0 || step.DelaySeconds > maxDelay {
		return "delay_seconds", fmt.Sprintf("Must be between 0 and %d seconds.", maxDelay)
	}
	switch step.Action {
	case "command":
		step.Payload = strings.TrimSpace(step.Payload)
		if n := utf8.RuneCountInString(step.Payload); n < 1 || n > maxCommand || strings.ContainsFunc(step.Payload, unicode.IsControl) {
			return "payload", fmt.Sprintf("Must be one command of at most %d characters.", maxCommand)
		}
	case "power":
		if !slices.Contains(core.PowerActions, step.Payload) {
			return "payload", "Must be start, stop, restart or kill."
		}
	case "backup":
		if step.Payload == "" {
			step.Payload = "0"
		}
		if n, err := strconv.Atoi(step.Payload); err != nil || n < 0 || n > maxKeep {
			return "payload", fmt.Sprintf("Backups to keep must be between 0 (all) and %d.", maxKeep)
		}
	default:
		return "action", "Must be command, power or backup."
	}
	return "", ""
}
