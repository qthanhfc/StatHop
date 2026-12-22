package receiver

import (
	"cmp"
	"context"
	"net/http"
	"os"
	"slices"
	"time"
)

type RecipientDelivery struct {
	Device Device
	State  string
}

// Retain terminal receipts after the staged bytes expire. The desktop displays
// at most 100 outgoing rows and a single selection contains at most 20 files.
func (s *Server) startDeliveryRecord(id string, recipients []*phoneSession) {
	history := &s.outbound
	if history.records == nil {
		history.records = make(map[string]map[uint64]RecipientDelivery)
	}
	if len(history.order) >= 120 {
		delete(history.records, history.order[0])
		history.order = history.order[1:]
	}
	history.order = append(history.order, id)
	record := make(map[uint64]RecipientDelivery, len(recipients))
	for _, p := range recipients {
		record[p.device.ID] = RecipientDelivery{p.device, "queued"}
	}
	history.records[id] = record
}

func (s *Server) DeliveryStatus(id string) []RecipientDelivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	var records []RecipientDelivery
	for _, r := range s.outbound.records[id] {
		records = append(records, r)
	}
	slices.SortFunc(records, func(a, b RecipientDelivery) int { return cmp.Compare(a.Device.ID, b.Device.ID) })
	return records
}

// RevokeFile removes one phone's grant while keeping the other recipients.
func (s *Server) RevokeFile(id string, deviceID uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	file := s.outbound.files[id]
	if file == nil || !time.Now().Before(file.expires) {
		return false
	}
	state := s.outbound.records[id][deviceID].State
	if state != "queued" && state != "visible" {
		return false
	}
	for phone := range file.grants {
		if phone.device.ID == deviceID {
			s.endGrant(file, phone, "revoked")
			phone.inboxUpdated()
			if len(file.grants) == 0 {
				s.removeOutboundFile(file)
			}
			return true
		}
	}
	return false
}

func (s *Server) endGrant(file *outboundFile, phone *phoneSession, state string) {
	if cancel := file.cancel[phone]; cancel != nil {
		cancel()
	}
	delete(file.grants, phone)
	delete(file.transfers, phone)
	delete(file.cancel, phone)
	if record := s.outbound.records[file.id]; record != nil {
		if item, ok := record[phone.device.ID]; ok && (item.State == "queued" || item.State == "visible") {
			item.State = state
			record[phone.device.ID] = item
		}
	}
}

func (s *Server) inboxReceipt(w http.ResponseWriter, r *http.Request) {
	var input struct {
		State string `json:"state"`
		Size  int64  `json:"size"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	if !phone.access.Has(ReceiveFiles) {
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	file := s.outbound.files[r.PathValue("id")]
	if file == nil || file.grants[phone] == "" || !time.Now().Before(file.expires) {
		http.NotFound(w, r)
		return
	}
	if (input.State != "visible" && input.State != "received") || (input.State == "received" && input.Size != file.size) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_receipt"})
		return
	}
	if record := s.outbound.records[file.id]; record != nil {
		item := record[phone.device.ID]
		if item.State == "queued" || item.State == "visible" {
			item.State = input.State
			record[phone.device.ID] = item
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

type revocableFile struct {
	file  *os.File
	grant context.Context
}

func (f *revocableFile) Read(p []byte) (int, error) {
	if err := f.grant.Err(); err != nil {
		return 0, err
	}
	return f.file.Read(p)
}
func (f *revocableFile) Seek(offset int64, whence int) (int64, error) {
	return f.file.Seek(offset, whence)
}
