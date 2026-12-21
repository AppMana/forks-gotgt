package iscsit

import (
	"bytes"
	"testing"

	"github.com/gostor/gotgt/pkg/api"
	"github.com/gostor/gotgt/pkg/config"
	"github.com/gostor/gotgt/pkg/scsi"
	_ "github.com/gostor/gotgt/pkg/scsi/backingstore"
	_ "github.com/gostor/gotgt/pkg/scsi/backingstore/remote"
)

type constRemoteBS struct {
	fill byte
}

func (c *constRemoteBS) ReadAt(p []byte, _ int64) (int, error) {
	for i := range p {
		p[i] = c.fill
	}
	return len(p), nil
}

func (c *constRemoteBS) WriteAt(p []byte, _ int64) (int, error) { return len(p), nil }
func (c *constRemoteBS) Sync() (int, error)                     { return 0, nil }
func (c *constRemoteBS) Unmap(_, _ int64) (int, error)          { return 0, nil }

func registerTestTarget(t *testing.T, drv *ISCSITargetDriver, name string, devID uint64, fill byte) {
	t.Helper()
	storage := config.BackendStorage{
		DeviceID:         devID,
		Path:             "RemBs:" + name,
		Online:           true,
		ThinProvisioning: true,
		BlockShift:       9,
		BackendType:      "RemBs",
		DeviceSize:       1 << 20,
	}
	if err := scsi.InitSCSILUMapEx(&storage, name, 0, &constRemoteBS{fill: fill}); err != nil {
		t.Fatalf("InitSCSILUMapEx(%s): %v", name, err)
	}
	cfg := &config.Config{
		ISCSIPortals: []config.ISCSIPortalInfo{{ID: 0, Portal: "127.0.0.1:3260"}},
		ISCSITargets: map[string]config.ISCSITarget{
			name: {TPGTs: map[string][]uint64{"1": {0}}, LUNs: map[string]uint64{"0": devID}},
		},
	}
	if err := drv.NewTarget(name, cfg); err != nil {
		t.Fatalf("NewTarget(%s): %v", name, err)
	}
}

func TestDynamicTargetDeleteDoesNotReuseActiveTID(t *testing.T) {
	svc := &scsi.SCSITargetService{Targets: []*api.SCSITarget{}}
	rawDrv, err := NewISCSITargetDriver(svc)
	if err != nil {
		t.Fatalf("NewISCSITargetDriver: %v", err)
	}
	drv := rawDrv.(*ISCSITargetDriver)

	const (
		iqnA = "iqn.2019-10.io.longhorn:vol-a"
		iqnB = "iqn.2019-10.io.longhorn:vol-b"
		iqnC = "iqn.2019-10.io.longhorn:vol-c"
	)
	registerTestTarget(t, drv, iqnA, 0x1111, 0xAA)
	registerTestTarget(t, drv, iqnB, 0x2222, 0xBB)
	if err := drv.DeleteTarget(iqnA, false); err != nil {
		t.Fatalf("DeleteTarget(%s): %v", iqnA, err)
	}
	registerTestTarget(t, drv, iqnC, 0x3333, 0xCC)
	t.Cleanup(func() {
		_ = drv.DeleteTarget(iqnB, true)
		_ = drv.DeleteTarget(iqnC, true)
	})

	tgtB := drv.iSCSITargets[iqnB]
	tgtC := drv.iSCSITargets[iqnC]
	if tgtB.TID == tgtC.TID {
		t.Fatalf("active targets %s and %s collided on TID=%d", iqnB, iqnC, tgtB.TID)
	}

	readCmd := &api.SCSICommand{
		OpCode:       byte(api.READ_10),
		SCB:          []byte{byte(api.READ_10), 0, 0, 0, 0, 0, 0, 0, 1, 0},
		InSDBBuffer:  &api.SCSIDataBuffer{Length: 512, Buffer: make([]byte, 512)},
		OutSDBBuffer: &api.SCSIDataBuffer{},
		SenseBuffer:  &api.SenseBuffer{},
	}
	if err := svc.AddCommandQueue(tgtC.TID, readCmd); err != nil {
		t.Fatalf("AddCommandQueue(tgtC): %v", err)
	}
	want := bytes.Repeat([]byte{0xCC}, 512)
	if !bytes.Equal(readCmd.InSDBBuffer.Buffer, want) {
		t.Fatalf("READ_10 on %s returned 0x%02x bytes from wrong target instead of 0xCC", iqnC, readCmd.InSDBBuffer.Buffer[0])
	}
}
