"""gen_openapi.py 响应语义单元测试（标准库 only）。

覆盖：SuccessStatus 声明、缺省 200 回落、DELETE 不再固定写成 200、
ResponseHeaders 进入 OpenAPI。入口：`python3 -m unittest scripts.test_gen_openapi`
"""

from __future__ import annotations

import importlib.util
import os
import re
import tempfile
import unittest
from pathlib import Path

_SPEC = importlib.util.spec_from_file_location(
    "gen_openapi", Path(__file__).resolve().with_name("gen_openapi.py")
)
gen_openapi = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(gen_openapi)

_TEMPLATE = """package testmod

import "github.com/guliangiam/guliangiam/internal/transport/http/route"

func Routes() []route.Definition {
	return []route.Definition{
		%s
	}
}
"""


def generate(route_fields: str) -> str:
    with tempfile.NamedTemporaryFile("w", suffix=".go", delete=False) as handle:
        handle.write(_TEMPLATE % route_fields)
        path = handle.name
    try:
        defs = gen_openapi.parse_routes_file(path, "testmod")
    finally:
        os.unlink(path)
    return gen_openapi.generate_openapi(defs)


def route(method: str, **extra: str) -> str:
    fields = {
        "Method": f'"{method}"',
        "Pattern": '"/api/v1/widgets"',
        "OperationID": '"WidgetOp"',
        "Summary": '"Widget operation"',
        "Permission": '"widgets:write"',
        "Surface": "route.SurfaceManagement",
    }
    fields.update({key: value for key, value in extra.items()})
    return "{" + ", ".join(f"{key}: {value}" for key, value in fields.items()) + "},"


class SuccessStatusTests(unittest.TestCase):
    def test_declared_status_is_used(self) -> None:
        spec = generate(route("POST", SuccessStatus="201"))
        self.assertIn("        '201':", spec)
        self.assertIn("          description: Resource created.", spec)
        self.assertNotIn("        '200':", spec)

    def test_http_constant_and_default_200(self) -> None:
        spec = generate(route("GET", SuccessStatus="http.StatusCreated"))
        self.assertIn("        '201':", spec)
        default = generate(route("GET"))
        self.assertIn("        '200':", default)
        self.assertIn("          description: Widget operation", default)


class DeleteStatusTests(unittest.TestCase):
    def test_delete_is_not_forced_to_200(self) -> None:
        spec = generate(route("DELETE"))
        self.assertIn("        '200':", spec)
        self.assertNotIn("        '204':", spec)
        self.assertIn("        '404':", spec)

    def test_delete_204_has_no_content(self) -> None:
        spec = generate(route("DELETE", SuccessStatus="204"))
        self.assertIn("        '204':", spec)
        self.assertNotIn("        '200':", spec)
        response = spec.split("        '204':", 1)[1].split("        '404':", 1)[0]
        self.assertNotIn("content:", response)
        self.assertIn("          description: No Content.", response)


class ResponseHeaderTests(unittest.TestCase):
    def test_headers_are_documented_on_declared_status(self) -> None:
        spec = generate(
            route(
                "POST",
                SuccessStatus="202",
                ResponseHeaders='[]string{"Location", "Retry-After"}',
            )
        )
        self.assertIn("        '202':", spec)
        self.assertIn("            Location:", spec)
        self.assertIn("            Retry-After:", spec)

    def test_redirect_status_has_headers_and_no_body(self) -> None:
        spec = generate(
            route(
                "POST",
                SuccessStatus="303",
                ResponseHeaders='[]string{"Location"}',
            )
        )
        response = spec.split("        '303':", 1)[1].split("        '500':", 1)[0]
        self.assertNotIn("content:", response)
        self.assertIn("            Location:", response)


class ErrorResponseTests(unittest.TestCase):
    def test_declaration_is_optional_and_output_is_stable(self) -> None:
        spec = generate(route("POST", SuccessStatus="201"))
        self.assertEqual(spec, generate(route("POST", SuccessStatus="201")))
        self.assertNotIn("        '409':", spec)
        self.assertNotIn("        '422':", spec)
        self.assertEqual(spec.count("        '500':"), 1)

    def test_declared_statuses_are_sorted_and_deduplicated(self) -> None:
        spec = generate(
            route("POST", SuccessStatus="201", ErrorResponses="[]int{422, 409, 409}")
        )
        self.assertEqual(spec.count("        '409':"), 1)
        self.assertEqual(spec.count("        '422':"), 1)
        self.assertLess(spec.index("        '409':"), spec.index("        '422':"))
        self.assertLess(spec.index("        '422':"), spec.index("        '500':"))


class RadiusProviderOptionTests(unittest.TestCase):
    def test_self_service_options_are_unpaginated_and_no_store(self) -> None:
        spec = generate(
            route(
                "GET",
                OperationID='"ListSelfRadiusMfaProviders"',
                Pattern='"/api/v1/auth/mfa-setup/radius-providers"',
                ResponseHeaders='[]string{"Cache-Control"}',
            )
        )
        operation = spec.split(
            "  /api/v1/auth/mfa-setup/radius-providers:", 1
        )[1].split("\ncomponents:", 1)[0]
        self.assertIn("$ref: '#/components/schemas/RadiusMfaProviderOptionList'", operation)
        self.assertNotIn("PaginatedResponse", operation)
        self.assertIn("Cache-Control:", operation)
        schema = spec.split("    RadiusMfaProviderOptionList:", 1)[1].split(
            "    RegisterOAuthClientRequest:", 1
        )[0]
        self.assertIn("      type: array", schema)
        self.assertIn("          - id", schema)
        self.assertIn("          - displayName", schema)
        for secret_field in ("clientSecret", "sharedSecret", "config"):
            self.assertNotIn(secret_field, schema)


class ApplicationDetailSchemaTests(unittest.TestCase):
    """The masked client-secret projection belongs only to the application detail read."""

    def test_get_application_references_the_dedicated_schema(self) -> None:
        spec = generate(
            route("GET", OperationID='"GetApplication"', Pattern='"/api/v1/applications/{id}"')
        )
        self.assertIn("$ref: '#/components/schemas/ApplicationDetail'", spec)

    def test_resource_detail_stays_opaque(self) -> None:
        spec = generate(route("GET"))
        self.assertIn(
            "    ResourceDetail:\n      type: object\n      additionalProperties: true\n",
            spec,
            "ResourceDetail must not gain application-only credential fields",
        )
        detail = spec.split("    ApplicationDetail:", 1)[1].split("    EntryTranscriptPage:", 1)[0]
        self.assertIn("clientSecretSet:", detail)
        self.assertIn("clientSecretMasked:", detail)
        self.assertNotIn("clientSecret:", detail, "plaintext key must never be declared")


class ProviderRequestSchemaTests(unittest.TestCase):
    def test_provider_request_schemas_match_transport_dto_fields(self) -> None:
        root = Path(__file__).resolve().parents[1]
        source = (root / "internal/transport/http/api/v1/providers/request.go").read_text()
        schemas = "\n".join(gen_openapi.generate_component_schemas())
        for schema_name, struct_name in (
            ("CreateProviderRequest", "CreateProviderRequest"),
            ("PatchProviderRequest", "PatchProviderRequest"),
            ("UpdateProviderConfigRequest", "UpdateProviderConfigRequest"),
        ):
            with self.subTest(schema=schema_name):
                body = re.search(rf"type {struct_name} struct \{{(.*?)\n\}}", source, re.S)
                self.assertIsNotNone(body)
                dto_fields = re.findall(r'json:"([^",]+)(,omitempty)?"', body.group(1))
                section = re.split(
                    r"\n    [A-Za-z]\w*:\n",
                    schemas.split(f"    {schema_name}:\n", 1)[1],
                    maxsplit=1,
                )[0]
                schema_fields = set(re.findall(r"^        (\w+):$", section, re.M))
                schema_required = set(re.findall(r"^        - (\w+)$", section, re.M))
                self.assertEqual({name for name, _ in dto_fields}, schema_fields)
                self.assertEqual(
                    {name for name, optional in dto_fields if not optional},
                    schema_required,
                )

    def test_provider_patch_declares_secret_and_revision_contract(self) -> None:
        schemas = "\n".join(gen_openapi.generate_component_schemas())
        patch = re.split(
            r"\n    [A-Za-z]\w*:\n",
            schemas.split("    PatchProviderRequest:\n", 1)[1],
            maxsplit=1,
        )[0]
        self.assertIn("        appSecret:", patch)
        self.assertIn("        revision:", patch)
        self.assertNotIn("        name:", patch)
        self.assertNotIn("        config:", patch)
        config = re.split(
            r"\n    [A-Za-z]\w*:\n",
            schemas.split("    UpdateProviderConfigRequest:\n", 1)[1],
            maxsplit=1,
        )[0]
        self.assertIn("        configType:", config)
        # 95911db5 intentionally added dedicated top-level write-only
        # credential re-entry for the IDV endpoint-host-change binding. The
        # secrets must stay separate from the non-secret ``config`` blob and
        # are only consumed by validateIDVEndpointCredentialBinding; runtime
        # masking/rotation/audit guarantees are covered by the Go provider
        # tests (idv_endpoint_patch_test.go, service_test.go).
        self.assertIn("        clientSecret:", config)
        self.assertIn("        password:", config)
        for secret_field in ("clientSecret", "password"):
            secret_block = re.split(
                r"\n        [A-Za-z]\w*:\n",
                config.split(f"        {secret_field}:\n", 1)[1],
                maxsplit=1,
            )[0]
            self.assertIn("          type: string", secret_block)
            self.assertIn("          format: password", secret_block)
            self.assertIn("          writeOnly: true", secret_block)
        self.assertIn("never stored in config", config)


class PatchUserGroupSchemaTests(unittest.TestCase):
    """PATCH component properties must follow the transport DTOs, not legacy UI fields."""

    @staticmethod
    def _component_section(schemas: str, schema_name: str) -> str:
        return re.split(
            r"\n    [A-Za-z]\w*:\n",
            schemas.split(f"    {schema_name}:\n", 1)[1],
            maxsplit=1,
        )[0]

    def _assert_matches_transport_dto(
        self, package: str, struct_name: str, schema_name: str
    ) -> None:
        root = Path(__file__).resolve().parents[1]
        source = (
            root / f"internal/transport/http/api/v1/{package}/request.go"
        ).read_text()
        body = re.search(
            rf"type {struct_name} struct \{{(.*?)\n\}}", source, re.S
        )
        self.assertIsNotNone(body)

        go_fields = re.findall(
            r'^[ \t]*[A-Z]\w*[ \t]+([*\[\]\w.]+)[ \t]+`json:"([^",]+)(?:,([^"]+))?"`',
            body.group(1),
            re.M,
        )
        self.assertTrue(go_fields)

        def wire_type(go_type: str) -> tuple[str, str | None, str | None]:
            if go_type in ("string", "*string"):
                return "string", None, None
            if go_type in ("bool", "*bool"):
                return "boolean", None, None
            if go_type in ("int", "*int"):
                return "integer", None, None
            if go_type in ("int64", "*int64"):
                return "integer", "int64", None
            if go_type in ("float64", "*float64"):
                return "number", "double", None
            if go_type == "[]string":
                return "array", None, "string"
            self.fail(f"unsupported DTO type in regression test: {go_type}")

        expected = {
            json_name: wire_type(go_type) for go_type, json_name, _ in go_fields
        }
        required = {
            json_name
            for _, json_name, options in go_fields
            if "omitempty" not in options.split(",")
        }

        schemas = "\n".join(gen_openapi.generate_component_schemas())
        section = self._component_section(schemas, schema_name)
        property_blocks = re.findall(
            r"^        (\w+):\n((?:          .*\n?)*)", section, re.M
        )
        actual = {}
        for name, block in property_blocks:
            property_type = re.search(r"^          type: (\w+)$", block, re.M)
            property_format = re.search(r"^          format: (\w+)$", block, re.M)
            item_type = re.search(
                r"^            type: (\w+)$", block, re.M
            )
            self.assertIsNotNone(property_type, name)
            actual[name] = (
                property_type.group(1),
                property_format.group(1) if property_format else None,
                item_type.group(1) if item_type else None,
            )

        schema_required = set(
            re.findall(r"^        - (\w+)$", section, re.M)
        )
        self.assertEqual(expected, actual)
        self.assertEqual(required, schema_required)
        self.assertNotIn("enum:", section)

    def test_patch_user_matches_runtime_dto(self) -> None:
        self._assert_matches_transport_dto(
            "users", "PatchUserRequest", "PatchUserRequest"
        )

    def test_patch_group_matches_runtime_dto_and_drops_description(self) -> None:
        self._assert_matches_transport_dto(
            "groups", "PatchGroupRequest", "PatchGroupRequest"
        )
        schemas = "\n".join(gen_openapi.generate_component_schemas())
        section = self._component_section(schemas, "PatchGroupRequest")
        self.assertNotIn("        description:", section)


if __name__ == "__main__":
    unittest.main()
