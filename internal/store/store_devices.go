package store

import (
	"encoding/json"
	"time"

	"crossdevicesync/internal/session"
)

// RecordOperation appends a device log entry. Repeated entries with the same
// EntryID are dropped, so retried syncs cannot produce duplicate log lines.
func (s *Store) RecordOperation(op Operation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.devices.Devices[op.DeviceID]
	if state == nil {
		state = &DeviceState{DeviceID: op.DeviceID}
		s.devices.Devices[op.DeviceID] = state
	}
	for _, existing := range state.Operations {
		if existing.EntryID == op.EntryID {
			return nil
		}
	}
	state.Operations = append(state.Operations, op)
	return s.persistDevices()
}

// MarkSync records the last successful sync time for a device.
func (s *Store) MarkSync(deviceID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.devices.Devices[deviceID]
	if state == nil {
		state = &DeviceState{DeviceID: deviceID}
		s.devices.Devices[deviceID] = state
	}
	synced := at.UTC()
	state.LastSyncAt = &synced
	return s.persistDevices()
}

// DeviceState returns a copy of one device's last-sync time and log.
func (s *Store) DeviceState(deviceID string) (DeviceState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.devices.Devices[deviceID]
	if !ok {
		return DeviceState{DeviceID: deviceID}, false
	}
	return cloneDeviceState(state), true
}

// AllDeviceStates returns every device's last-sync time and log.
func (s *Store) AllDeviceStates() []DeviceState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.devices.Devices))
	for id := range s.devices.Devices {
		ids = append(ids, id)
	}
	out := make([]DeviceState, 0, len(ids))
	for _, id := range ids {
		out = append(out, cloneDeviceState(s.devices.Devices[id]))
	}
	return out
}

func cloneDeviceState(state *DeviceState) DeviceState {
	raw, _ := json.Marshal(state)
	var copy DeviceState
	_ = json.Unmarshal(raw, &copy)
	return copy
}

func applyResolution(sess *session.Session, conflict *session.Conflict, resolution session.Resolution) {
	session.ApplyResolution(sess, conflict, resolution, time.Now().UTC())
}

func clone[T any](v *T) *T {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return &out
}
