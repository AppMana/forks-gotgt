package scsi

import (
	"testing"

	"github.com/google/uuid"
	"github.com/gostor/gotgt/pkg/api"
)

func TestDeleteTargetRefusesActiveSession(t *testing.T) {
	service := NewSCSITargetService()
	name := "iqn.test:" + uuid.NewString()
	target, err := service.NewSCSITarget(92831, "iscsi", name)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := uuid.New()
	target.ITNexus[sessionID] = &api.ITNexus{ID: sessionID}
	if err := service.DeleteTarget(name, false); err == nil {
		t.Fatal("expected active session to prevent target deletion")
	}
	if _, ok := target.ITNexus[sessionID]; !ok {
		t.Fatal("failed deletion mutated the active target")
	}
	delete(target.ITNexus, sessionID)
	if err := service.DeleteTarget(name, false); err != nil {
		t.Fatalf("delete disconnected target: %v", err)
	}
}
