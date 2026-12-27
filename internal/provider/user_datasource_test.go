// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccUserDataSource(t *testing.T) {
	uid := uuid.New().String()
	email := fmt.Sprintf("acceptance-tests+millie+%s@allquiet.app", uid)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccUserDataSourceConfig("Millie Bobby Brown", email),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.allquiet_user.test_by_email", "email", email),
				),
			},
		},
	})
}

func TestAccUserDataSourceExample(t *testing.T) {
	testAccDataSourceExample(t, "../../examples/data-sources/allquiet_user/data-source.tf", func(_ string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("data.allquiet_user.test_by_email", "display_name", "Millie Bobby Brown"),
		)
	})
}

func testAccUserDataSourceConfig(displayName, email string) string {
	return fmt.Sprintf(`

		resource "allquiet_user" "test" {
			display_name = %[1]q
			email        = %[2]q
		}

		data "allquiet_user" "test_by_email" {
			email = %[2]q
			depends_on = [allquiet_user.test]
		}
	`, displayName, email)
}
