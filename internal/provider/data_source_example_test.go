package provider

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	exampleTeamName  = "(TF Acceptance Test) Team"
	exampleUserEmail = "acceptance-tests+millie@allquiet.app"
)

// The data source examples look up a team and a user by name. The test creates both under names of its own,
// so it does not depend on what the organization of the API key already contains.
func testAccDataSourceExample(t *testing.T, path string, check func(teamName string) resource.TestCheckFunc) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	id := uuid.New().String()
	teamName := exampleTeamName + " " + id
	userEmail := strings.Replace(exampleUserEmail, "@", "+"+id+"@", 1)
	example := strings.NewReplacer(exampleTeamName, teamName, exampleUserEmail, userEmail).Replace(string(content))
	existing := `
resource "allquiet_team" "existing" {
  display_name = "` + teamName + `"
}

resource "allquiet_user" "existing" {
  display_name = "Millie Bobby Brown"
  email        = "` + userEmail + `"
}

resource "allquiet_team_membership" "existing" {
  team_id = allquiet_team.existing.id
  user_id = allquiet_user.existing.id
  role    = "Member"
}
`

	testAccSteps(t,
		resource.TestStep{Config: existing},
		resource.TestStep{Config: existing + example, Check: check(teamName)},
	)
}
