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
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every field a user's update of a managed row can carry is either compared by the kind's change check (locked),
// the description (editable), or not a user-editable value at all (identity). A field added to an input fails here
// until it is classified, and a locked one is then added to the change check.
func TestEveryManagedInputFieldIsClassified(t *testing.T) {
	identity := []string{"Handle", "CreatedBy"}
	editable := []string{"Description"}
	for _, c := range []struct {
		input  any
		locked []string
	}{
		{LLMProviderInput{}, []string{"DisplayName", "Template", "Upstream", "ModelProviders", "OpenAPI"}},
		{MCPServerInput{}, []string{
			"DisplayName", "Upstream", "SpecVersions", "Tools", "Prompts", "Resources", "ServerInfo",
		}},
		{LLMProviderTemplateInput{}, []string{"DisplayName", "Metadata"}},
	} {
		typ := reflect.TypeOf(c.input)
		for i := range typ.NumField() {
			name := typ.Field(i).Name
			classified := slices.Contains(identity, name) || slices.Contains(editable, name) || slices.Contains(c.locked, name)
			assert.True(t, classified, "%s.%s is neither locked, editable nor identity", typ.Name(), name)
		}
	}
}
