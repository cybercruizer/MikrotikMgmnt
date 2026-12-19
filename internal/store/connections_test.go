package store

import (
	"path/filepath"
	"testing"
)

func TestStoreSaveLoadAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connections.json")
	s, err := Load(path)
	if err != nil {
		t.Fatalf("load empty: %v", err)
	}

	core := s.Upsert(SavedConnection{
		Name:         "Core-RB4011",
		Host:         "192.168.88.1",
		User:         "admin",
		Password:     "secret",
		SavePassword: true,
		Group:        "Core",
		Insecure:     true,
	})
	branch := s.Upsert(SavedConnection{
		Name:         "Branch-hEX",
		Host:         "10.10.0.2",
		User:         "admin",
		Password:     "should-not-persist",
		SavePassword: false,
		Group:        "Branch",
		ViaID:        core.ID,
		Insecure:     true,
	})

	if err := s.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	s2, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(s2.Connections) != 2 {
		t.Fatalf("expected 2 connections, got %d", len(s2.Connections))
	}

	gotCore, ok := s2.FindByID(core.ID)
	if !ok || gotCore.Password != "secret" {
		t.Fatalf("expected core password persisted, got %+v", gotCore)
	}
	gotBranch, ok := s2.FindByID(branch.ID)
	if !ok || gotBranch.Password != "" {
		t.Fatalf("expected branch password cleared when SavePassword=false, got %+v", gotBranch)
	}

	chain, err := s2.ViaChain(branch.ID)
	if err != nil {
		t.Fatalf("via chain: %v", err)
	}
	if len(chain) != 2 || chain[0].ID != core.ID || chain[1].ID != branch.ID {
		t.Fatalf("unexpected chain: %+v", chain)
	}

	if !s2.Delete(core.ID) {
		t.Fatalf("expected delete to return true")
	}
	gotBranch, _ = s2.FindByID(branch.ID)
	if gotBranch.ViaID != "" {
		t.Fatalf("expected dangling ViaID to be cleared, got %q", gotBranch.ViaID)
	}
}

func TestViaChainCycle(t *testing.T) {
	s := &Store{
		Connections: []SavedConnection{
			{ID: "a", Name: "A", ViaID: "b"},
			{ID: "b", Name: "B", ViaID: "a"},
		},
	}
	if _, err := s.ViaChain("a"); err == nil {
		t.Fatal("expected cycle error, got nil")
	}
}
