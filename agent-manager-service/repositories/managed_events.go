// Copyright (c) 2026, Choreo Labs LLC. (https://choreolabs.com).
//
// Choreo Labs LLC licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/wso2/agent-manager/agent-manager-service/models"
	"github.com/wso2/agent-manager/agent-manager-service/utils"
)

type managerKey struct{}

type manager struct{ module, label string }

// WithManager marks ctx as a write by module, from the source label names, so the events the write raises say
// which module manages the row. A create raises its event before the row's managed record exists, so the
// record cannot say it yet.
func WithManager(ctx context.Context, module, label string) context.Context {
	return context.WithValue(ctx, managerKey{}, manager{module: module, label: label})
}

// addManaged adds to an event's object which module manages the row, if one does: the module ctx names, else the
// row's managed record in tx.
func addManaged(ctx context.Context, tx *gorm.DB, kind, id string, object map[string]any) error {
	if m, ok := ctx.Value(managerKey{}).(manager); ok {
		object["managed"] = map[string]any{"manager": m.module, "sourceLabel": m.label}
		return nil
	}
	rid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	var rec models.ManagedResource
	err = tx.Where("kind = ? AND resource_id = ?", kind, rid).Take(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	object["managed"] = map[string]any{"manager": rec.Manager, "sourceLabel": rec.SourceLabel}
	return nil
}

// managerOf is the module that manages the row, or "" when none does.
func managerOf(ctx context.Context, tx *gorm.DB, kind string, id uuid.UUID) (string, error) {
	var rec models.ManagedResource
	err := tx.WithContext(ctx).Where("kind = ? AND resource_id = ?", kind, id).Take(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading which module manages %s %s: %w", kind, id, err)
	}
	return rec.Manager, nil
}

// guardManagedUpdate refuses a user's update of a managed row that changes a locked field; changed names them.
// The managing module's own writes, which Apply marks with WithManager, are not refused. Call it after locking the
// row, so the owner and the stored fields cannot change before the write.
func guardManagedUpdate(ctx context.Context, tx *gorm.DB, kind string, id uuid.UUID, changed func() []string) error {
	if _, ok := ctx.Value(managerKey{}).(manager); ok {
		return nil
	}
	mgr, err := managerOf(ctx, tx, kind, id)
	if err != nil || mgr == "" {
		return err
	}
	if fields := changed(); len(fields) > 0 {
		return &utils.ManagedFieldLockedError{Manager: mgr, Fields: fields}
	}
	return nil
}

// guardManagedDelete refuses deleting a managed row; call it after locking the row.
func guardManagedDelete(ctx context.Context, tx *gorm.DB, kind string, id uuid.UUID) error {
	mgr, err := managerOf(ctx, tx, kind, id)
	if err != nil || mgr == "" {
		return err
	}
	return &utils.ManagedByModuleError{Manager: mgr}
}

// jsonEqual reports two JSON values as equal when they decode to the same thing once empty values are dropped:
// absent, null, "", [] and {} are equal at any depth, as the API's documents leave them out.
func jsonEqual(a, b []byte) bool {
	decode := func(x []byte) (any, bool) {
		if strings.TrimSpace(string(x)) == "" {
			return nil, true
		}
		var v any
		if json.Unmarshal(x, &v) != nil {
			return nil, false
		}
		return pruneEmpty(v), true
	}
	va, okA := decode(a)
	vb, okB := decode(b)
	if !okA || !okB {
		return string(a) == string(b)
	}
	return reflect.DeepEqual(va, vb)
}

// pruneEmpty drops empty values from decoded JSON, returning nil when nothing is left.
func pruneEmpty(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if t[k] = pruneEmpty(e); t[k] == nil {
				delete(t, k)
			}
		}
		if len(t) == 0 {
			return nil
		}
	case []any:
		for i, e := range t {
			t[i] = pruneEmpty(e)
		}
		if len(t) == 0 {
			return nil
		}
	case string:
		if t == "" {
			return nil
		}
	}
	return v
}
