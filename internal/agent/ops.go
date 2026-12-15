package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"t11n/panel/internal/runtime"
)

type RuntimeParams struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, errors.New("missing params")
	}
	return v, json.Unmarshal(raw, &v)
}

// RegisterOps wires the allowed operations. Add new capabilities here only.
func RegisterOps(s *Server, reg *runtime.Registry) {
	s.Handle("ping", 5*time.Second, func(context.Context, json.RawMessage, func(string)) (any, error) {
		return "pong", nil
	})

	s.Handle("runtime.providers", 15*time.Second, func(ctx context.Context, _ json.RawMessage, _ func(string)) (any, error) {
		return reg.Infos(ctx), nil
	})

	s.Handle("runtime.remote", 60*time.Second, func(ctx context.Context, raw json.RawMessage, _ func(string)) (any, error) {
		p, err := decode[RuntimeParams](raw)
		if err != nil {
			return nil, err
		}
		prov, err := reg.Get(p.Name)
		if err != nil {
			return nil, err
		}
		return prov.ListRemote(ctx)
	})

	s.Handle("runtime.installed", 30*time.Second, func(ctx context.Context, raw json.RawMessage, _ func(string)) (any, error) {
		p, err := decode[RuntimeParams](raw)
		if err != nil {
			return nil, err
		}
		prov, err := reg.Get(p.Name)
		if err != nil {
			return nil, err
		}
		return prov.ListInstalled(ctx)
	})

	mutate := func(install bool) Handler {
		return func(ctx context.Context, raw json.RawMessage, log func(string)) (any, error) {
			p, err := decode[RuntimeParams](raw)
			if err != nil {
				return nil, err
			}
			prov, err := reg.Get(p.Name)
			if err != nil {
				return nil, err
			}
			unlock := reg.Lock(p.Name)
			defer unlock()
			if install {
				err = prov.Install(ctx, p.Version, log)
			} else {
				err = prov.Uninstall(ctx, p.Version, log)
			}
			return map[string]bool{"ok": err == nil}, err
		}
	}
	s.Handle("runtime.install", 45*time.Minute, mutate(true))
	s.Handle("runtime.uninstall", 10*time.Minute, mutate(false))
}
