package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	handler "github.com/xtls/xray-core/app/proxyman/command"
	"google.golang.org/protobuf/proto"
)

type liveUpdate struct {
	in     *inboundRoster
	remove []string
	add    []entry
}

// SyncOne reconciles one email across its current and requested assignments.
func (r *Roster) SyncOne(ctx context.Context, client handler.HandlerServiceClient, user User) error {
	return r.sync(ctx, client, []User{user}, true)
}

// SyncBatch applies the indexed, non-authoritative chunked update. Its
// removals precede additions, and eligible additions keep row order.
func (r *Roster) SyncBatch(ctx context.Context, client handler.HandlerServiceClient, users []User) error {
	return r.sync(ctx, client, users, false)
}

func (r *Roster) sync(ctx context.Context, client handler.HandlerServiceClient, users []User, keepInvalidWireGuard bool) error {
	plan, planErr := r.plan(users, keepInvalidWireGuard)
	var failures []error
	if planErr != nil {
		failures = append(failures, planErr)
	}
	for _, update := range plan {
		for _, email := range update.remove {
			if ctx.Err() != nil {
				return errors.Join(append(failures, ctx.Err())...)
			}
			if err := r.remove(ctx, client, update.in, email); err != nil {
				failures = append(failures, err)
			}
		}
		for _, next := range update.add {
			if ctx.Err() != nil {
				return errors.Join(append(failures, ctx.Err())...)
			}
			if err := r.add(ctx, client, update.in, next); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func (r *Roster) plan(users []User, keepInvalidWireGuard bool) ([]*liveUpdate, error) {
	byTag := make(map[string]*liveUpdate)
	ensure := func(in *inboundRoster) *liveUpdate {
		if byTag[in.Tag] == nil {
			byTag[in.Tag] = &liveUpdate{in: in}
		}
		return byTag[in.Tag]
	}
	var err error
	for _, user := range users {
		keep := make(map[string]bool, len(user.Inbounds))
		for _, tag := range user.Inbounds {
			if _, exists := keep[tag]; exists {
				continue
			}
			keep[tag] = false
			in := r.byTag[tag]
			if in == nil {
				continue
			}
			if keepInvalidWireGuard && in.Protocol == "wireguard" && invalidWireGuard(user.Proxies.WireGuard) {
				keep[tag] = true
				err = errors.Join(err, fmt.Errorf("invalid WireGuard account for %q on %q", user.Email, tag))
				continue
			}
			next, ok := resolve(in.Inbound, user)
			if !ok {
				continue
			}
			keep[tag] = true
			if in.Protocol == "vless" && in.Flow != "" {
				next.Flow = in.Flow
			}
			current, exists := in.entries[in.key(user.Email)]
			if !exists || !current.entry.equal(next) {
				update := ensure(in)
				update.add = append(update.add, next)
			}
		}
		folded := strings.ToLower(user.Email)
		removeDeparted := func(key string) {
			for in := range r.byUser[key] {
				if !keep[in.Tag] && in.key(user.Email) == key {
					update := ensure(in)
					update.remove = append(update.remove, user.Email)
				}
			}
		}
		removeDeparted(folded)
		if folded != user.Email {
			removeDeparted(user.Email)
		}
	}

	var plan []*liveUpdate
	for _, tag := range slices.Sorted(maps.Keys(byTag)) {
		update := byTag[tag]
		slices.Sort(update.remove)
		update.remove = slices.Compact(update.remove)
		plan = append(plan, update)
	}
	return plan, err
}

func (r *Roster) remove(ctx context.Context, client handler.HandlerServiceClient, in *inboundRoster, email string) error {
	if _, known := in.entries[in.key(email)]; !known {
		return nil
	}
	err := alterUser(ctx, client, in.Tag, &handler.RemoveUserOperation{Email: email})
	if err != nil {
		observed, readErr := getUser(ctx, client, in.Tag, email)
		if readErr != nil || observed != nil {
			return fmt.Errorf("remove account from %q: %w", in.Tag, err)
		}
	}
	in.dirty = true
	r.forget(in, email)
	return nil
}

func (r *Roster) add(ctx context.Context, client handler.HandlerServiceClient, in *inboundRoster, a entry) error {
	if err := a.validate(in.Inbound); err != nil {
		return fmt.Errorf("invalid live account for %q: %w", in.Tag, err)
	}
	if old, exists := in.entries[in.key(a.Email)]; exists &&
		(in.Protocol != "wireguard" || old.PublicKey != a.PublicKey || old.PreSharedKey != "" && a.PreSharedKey == "") {
		if err := r.remove(ctx, client, in, old.Email); err != nil {
			return err
		}
	}
	native := a.native(in.Inbound)
	err := alterUser(ctx, client, in.Tag, &handler.AddUserOperation{User: native})
	if err != nil {
		observed, readErr := getUser(ctx, client, in.Tag, a.Email)
		if readErr != nil || !proto.Equal(native, observed) {
			return fmt.Errorf("add account to %q: %w", in.Tag, err)
		}
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	in.dirty = true
	r.store(in, record{entry: a, raw: raw})
	return nil
}
