package main

// Setting up a cluster from the web UI: a standalone host can become a leader,
// or join a leader with a join code, without a restart and without a command
// line. Both are console writes (an admin session, same origin) and are
// remembered, so the next start keeps the role.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// leaderMarkerName in the data directory makes this host a leader at every
// start, as --leader does. Written when the role is chosen in the web UI.
const leaderMarkerName = "cluster-leader"

func hasLeaderMarker(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, leaderMarkerName))
	return err == nil
}

func writeLeaderMarker(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, leaderMarkerName),
		[]byte("This host leads its curveping cluster (chosen in the web UI). Delete this file to stop leading.\n"), 0o600)
}

// roleBox holds a role chosen in the web UI; a nil c is standalone.
type roleBox struct{ c *Cluster }

// cluster is the current role: the one chosen in the web UI, else the start-up one.
func (c *Config) cluster() *Cluster {
	if b := c.live.Load(); b != nil {
		return b.c
	}
	return c.Cluster
}

func (c *Config) setCluster(x *Cluster) { c.live.Store(&roleBox{c: x}) }

var errNotStandalone = errors.New("this curveping is already in a cluster")

// becomeLeader is POST /api/cluster/leader.
func (a *webApp) becomeLeader(w http.ResponseWriter, r *http.Request, _ int64) {
	a.cfg.roleMu.Lock()
	defer a.cfg.roleMu.Unlock()
	if a.cfg.cluster() != nil {
		jsonErr(w, http.StatusConflict, errNotStandalone.Error())
		return
	}
	if err := writeLeaderMarker(a.cfg.DataDir); err != nil {
		internalErr(w, fmt.Errorf("saving the leader role: %w", err))
		return
	}
	// Promotion: the account table this host has (a former follower's
	// replica included) becomes the authoritative one, version and all.
	if err := a.userStore.makeAuthoritative(); err != nil {
		_ = os.Remove(filepath.Join(a.cfg.DataDir, leaderMarkerName))
		internalErr(w, fmt.Errorf("making the accounts local: %w", err))
		return
	}
	leader := newLeader()
	leader.users = a.userStore
	a.cfg.setCluster(leader)
	log.Printf("cluster: this host is now a leader (chosen in the web UI)")
	writeJSON(w, map[string]any{"role": roleLeader})
}

// followLeader is POST /api/cluster/follow: join a leader with a join code.
func (a *webApp) followLeader(w http.ResponseWriter, r *http.Request, _ int64) {
	var body struct {
		Leader   string `json:"leader"`
		Code     string `json:"code"`
		NodeName string `json:"node_name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Code) == "" {
		jsonErr(w, http.StatusBadRequest, "a join code is needed: make one on the leader")
		return
	}
	if strings.TrimSpace(body.NodeName) == "" {
		body.NodeName, _ = os.Hostname()
	}
	a.cfg.roleMu.Lock()
	if a.cfg.cluster() != nil {
		a.cfg.roleMu.Unlock()
		jsonErr(w, http.StatusConflict, errNotStandalone.Error())
		return
	}
	a.cfg.roleMu.Unlock()
	_, pin := splitJoinCode(body.Code)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	f, err := joinCluster(ctx, a.cfg.DataDir, body.Leader, body.NodeName, body.Code, newFollower(clusterFile{Leader: body.Leader, LeaderKey: pin}).client)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, strings.Replace(err.Error(), "--join needs", "the leader field needs", 1))
		return
	}
	a.cfg.roleMu.Lock()
	if winner := a.cfg.cluster(); winner != nil {
		// Another join (or becoming leader) won while this one was talking
		// to the leader. Never delete the winner's cluster file: put it
		// back if this join overwrote it, and remove only our own file
		// when the winner is a leader, which has none.
		if winner.file.Token != "" {
			_ = writeClusterFile(a.cfg.DataDir, winner.file)
		} else if cur, ok, err := readClusterFile(a.cfg.DataDir); err == nil && ok &&
			cur.NodeID == f.NodeID && cur.Token == f.Token {
			_ = os.Remove(filepath.Join(a.cfg.DataDir, clusterFileName))
		}
		a.cfg.roleMu.Unlock()
		jsonErr(w, http.StatusConflict, errNotStandalone.Error())
		return
	}
	c := newFollower(f)
	c.users = a.userStore
	a.cfg.setCluster(c)
	a.cfg.roleMu.Unlock()
	log.Printf("cluster: the leader's accounts will replace this host's account table at the first sync")
	goBackground(func() { c.syncLoop(a.store, a.run, c.until(a.cfg.Stop)) })
	goBackground(func() { c.reportLoop(a.store, c.until(a.cfg.Stop)) })
	log.Printf("cluster: joined %s as %q (from the web UI)", f.Leader, f.NodeName)
	writeJSON(w, map[string]any{"role": roleFollower, "leader": f.Leader, "node_name": f.NodeName})
}

// leaveCluster is POST /api/cluster/leave: a follower leaves its leader (its
// synced targets are kept as local ones, or stopped), a leader stops leading.
// Either way this host is standalone afterwards, now and at the next start.
func (a *webApp) leaveCluster(w http.ResponseWriter, r *http.Request, _ int64) {
	var body struct {
		Synced string `json:"synced"` // follower: keep (default) or stop
	}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	if body.Synced == "" {
		body.Synced = "keep"
	}
	if body.Synced != "keep" && body.Synced != "stop" {
		jsonErr(w, http.StatusBadRequest, `synced must be "keep" or "stop"`)
		return
	}
	a.cfg.roleMu.Lock()
	defer a.cfg.roleMu.Unlock()
	c := a.cfg.cluster()
	switch {
	case c == nil:
		jsonErr(w, http.StatusConflict, "this curveping is not in a cluster")
	case c.Role == roleLeader:
		if a.cfg.LeaderFlag {
			jsonErr(w, http.StatusConflict, "this curveping was started with --leader: remove that flag and restart to stop leading")
			return
		}
		if err := os.Remove(filepath.Join(a.cfg.DataDir, leaderMarkerName)); err != nil && !errors.Is(err, os.ErrNotExist) {
			internalErr(w, fmt.Errorf("removing the leader role: %w", err))
			return
		}
		a.cfg.setCluster(nil)
		log.Printf("cluster: this host no longer leads (from the web UI); its followers keep probing what they last had, and its accounts are its own again")
		writeJSON(w, map[string]any{"role": "standalone"})
	default:
		// Under syncMu no pull is applying. If the database change fails the
		// node is still a working follower: nothing was stopped yet.
		c.syncMu.Lock()
		n, err := a.store.leaveCluster(body.Synced == "keep")
		if err != nil {
			c.syncMu.Unlock()
			internalErr(w, err)
			return
		}
		c.quitOnce.Do(func() { close(c.quit) }) // ends both loops and any request in flight
		c.syncMu.Unlock()
		if err := os.Remove(filepath.Join(a.cfg.DataDir, clusterFileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
			// The targets are already local: run standalone now, and say why
			// the next start would rejoin.
			a.cfg.setCluster(nil)
			a.run.Reload()
			internalErr(w, fmt.Errorf("left, but could not remove %s (delete it before the next start): %w", clusterFileName, err))
			return
		}
		if err := a.run.Reload(); err != nil {
			log.Printf("reload after leaving: %v", err)
		}
		// The synced accounts stay as this host's own table, independent
		// of the leader from here on.
		if err := a.userStore.makeAuthoritative(); err != nil {
			log.Printf("cluster: making the accounts local after leaving: %v", err)
		}
		a.cfg.setCluster(nil)
		log.Printf("cluster: left %s from the web UI; %d synced target(s) %s", c.file.Leader, n, map[bool]string{true: "kept as local", false: "stopped"}[body.Synced == "keep"])
		writeJSON(w, map[string]any{"role": "standalone", "targets": n, "node_name": c.file.NodeName})
	}
}
