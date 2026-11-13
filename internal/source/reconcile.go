package source

import "sort"

// Rename moves a stored note to a new path, keeping its cards and review history.
type Rename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ReconcilePlan is what the server must do to match the client's view of the vault.
type ReconcilePlan struct {
	// Need lists paths whose content the client must upload (new or changed).
	Need []string `json:"need"`
	// Gone lists stored paths that no longer exist on the client.
	Gone []string `json:"gone"`
	// Renames are stored notes found at a new path with identical content.
	Renames []Rename `json:"renames"`
}

// PlanReconcile compares stored note hashes with the client's hashes.
//
// A stored path missing on the client and a client path missing on the server
// with the same hash are paired as a rename (this catches `mv` done while
// Obsidian was closed). When several candidates share a hash they are paired in
// sorted path order so the result is deterministic.
//
// @param stored path -> hex sha256 of active notes on the server.
// @param incoming path -> hex sha256 of tracked notes on the client.
// @returns the plan with every list sorted.
func PlanReconcile(stored, incoming map[string]string) ReconcilePlan {
	var plan ReconcilePlan
	var missing []string // on client, not on server
	for p, h := range incoming {
		sh, ok := stored[p]
		switch {
		case !ok:
			missing = append(missing, p)
		case sh != h:
			plan.Need = append(plan.Need, p)
		}
	}
	goneByHash := map[string][]string{}
	for p, h := range stored {
		if _, ok := incoming[p]; !ok {
			goneByHash[h] = append(goneByHash[h], p)
		}
	}
	for _, ps := range goneByHash {
		sort.Strings(ps)
	}

	sort.Strings(missing)
	for _, p := range missing {
		h := incoming[p]
		if candidates := goneByHash[h]; len(candidates) > 0 {
			plan.Renames = append(plan.Renames, Rename{From: candidates[0], To: p})
			goneByHash[h] = candidates[1:]
			continue
		}
		plan.Need = append(plan.Need, p)
	}
	for _, ps := range goneByHash {
		plan.Gone = append(plan.Gone, ps...)
	}
	sort.Strings(plan.Need)
	sort.Strings(plan.Gone)
	return plan
}
