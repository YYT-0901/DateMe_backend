package httpserver

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"dateme/internal/service"
	"dateme/web"
)

const productVersion = "1.11.1"
const skillFilename = "dateme-skill-v" + productVersion + ".zip"

type skillBundle struct {
	archive  []byte
	checksum string
}

func buildSkillBundle() (skillBundle, error) {
	contract, err := json.MarshalIndent(agentOpenAPI(), "", "  ")
	if err != nil {
		return skillBundle{}, err
	}
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for _, name := range []string{"SKILL.md", "references/openapi.json", "references/safety.md", "references/examples.md"} {
		body := contract
		if name != "references/openapi.json" {
			body, err = web.Files.ReadFile("skill/" + name)
			if err != nil {
				return skillBundle{}, err
			}
		}
		f, err := archive.CreateHeader(&zip.FileHeader{Name: "dateme-skill/" + name, Method: zip.Store})
		if err != nil {
			return skillBundle{}, err
		}
		if _, err := f.Write(body); err != nil {
			return skillBundle{}, err
		}
	}
	if err := archive.Close(); err != nil {
		return skillBundle{}, err
	}
	hash := sha256.Sum256(data.Bytes())
	return skillBundle{data.Bytes(), hex.EncodeToString(hash[:])}, nil
}

type schema = map[string]any

func kind(t string) schema         { return schema{"type": t} }
func reference(name string) schema { return schema{"$ref": "#/components/schemas/" + name} }
func array(item schema) schema     { return schema{"type": "array", "items": item} }
func object(fields map[string]any, required ...string) schema {
	out := schema{"type": "object", "properties": fields}
	if len(required) != 0 {
		out["required"] = required
	}
	return out
}
func dateTime() schema                   { return schema{"type": "string", "format": "date-time"} }
func stringEnum(values ...string) schema { return schema{"type": "string", "enum": values} }

func reflectSchema(t reflect.Type) schema {
	if t == reflect.TypeFor[time.Time]() {
		return dateTime()
	}
	switch t.Kind() {
	case reflect.Pointer:
		return reflectSchema(t.Elem())
	case reflect.Bool:
		return kind("boolean")
	case reflect.String:
		return kind("string")
	case reflect.Int, reflect.Int64:
		return kind("integer")
	case reflect.Slice:
		return array(reflectSchema(t.Elem()))
	case reflect.Struct:
		props := map[string]any{}
		var required []string
		for f := range t.Fields() {
			if f.Anonymous {
				sub := reflectSchema(f.Type)
				for k, v := range sub["properties"].(map[string]any) {
					props[k] = v
				}
				if names, ok := sub["required"].([]string); ok {
					required = append(required, names...)
				}
				continue
			}
			name, _, optional := strings.Cut(f.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			property := reflectSchema(f.Type)
			if format := f.Tag.Get("schema"); format != "" {
				property["format"] = format
			}
			if enum := f.Tag.Get("enum"); enum != "" {
				property["enum"] = strings.Split(enum, ",")
			}
			props[name] = property
			if !optional {
				required = append(required, name)
			}
		}
		return object(props, required...)
	default:
		// Map-based service projections have explicit schemas below.
		return kind("object")
	}
}

func contractSchemas() schema {
	str, boolean, integer, instant := kind("string"), kind("boolean"), kind("integer"), dateTime()
	stringsArray := array(str)
	nullableID := schema{"type": []string{"string", "null"}}
	bookingStatus := stringEnum("pending", "confirmed", "rejected", "withdrawn", "expired", "cancelled")
	summary := schema{"id": str, "owner": str, "requester": str, "title": str, "start": instant,
		"end": instant, "status": bookingStatus}
	version := object(schema{"id": str, "number": integer, "start": instant, "end": instant, "title": str,
		"by": str, "at": instant, "previous": nullableID}, "id", "number", "start", "end", "title", "by", "at", "previous")
	detail := schema{"place": str, "notes": str, "reason": str, "revision": integer,
		"versions": array(version), "publishName": boolean, "publicName": str, "detailUsers": stringsArray}
	for k, v := range summary {
		detail[k] = v
	}
	busy := object(schema{"readable": schema{"const": false}, "start": instant, "end": instant, "title": str},
		"readable", "start", "end")
	full := object(schema{"readable": schema{"const": true}, "id": str, "owner": str, "start": instant, "end": instant,
		"title": str, "place": str, "notes": str, "publishName": boolean, "publicName": str,
		"bookingId": str, "requester": str, "detailUsers": stringsArray}, "readable", "id", "owner", "start", "end", "title", "place", "notes", "detailUsers")
	page := func(item schema) schema {
		return object(schema{"items": array(item), "next_cursor": str}, "items")
	}
	return schema{
		"Capabilities": reflectSchema(reflect.TypeFor[agentCapabilities]()),
		"Calendar": object(schema{"user_id": str, "timezone": str, "from": instant, "to": instant,
			"activities":   array(schema{"oneOf": []schema{busy, full}}),
			"availability": array(object(schema{"start": instant, "end": instant}, "start", "end"))},
			"user_id", "timezone", "from", "to", "activities", "availability"),
		"FriendPage":    page(reflectSchema(reflect.TypeFor[service.AgentProfile]())),
		"BookingPage":   page(object(summary, "id", "owner", "requester", "title", "start", "end", "status")),
		"BookingDetail": object(detail, "id", "owner", "requester", "start", "end", "status", "revision", "versions"),
		"ProposalPage": page(object(schema{"id": str, "booking": str, "kind": stringEnum("change", "cancel"),
			"status": stringEnum("pending", "approved", "rejected", "expired"), "from": str, "to": str,
			"base": integer, "reason": str, "start": instant, "end": instant},
			"id", "booking", "kind", "status", "from", "to", "base", "reason")),
		"NoticePage": page(object(schema{"id": str, "title": str, "body": str, "booking": nullableID,
			"read": boolean, "at": instant}, "id", "title", "body", "read", "at")),
		"WriteResult": reflectSchema(reflect.TypeFor[service.AgentWriteResult]()),
		"Error": object(schema{"error": object(schema{"code": str, "message": str, "request_id": str, "details": kind("object")},
			"code", "message", "request_id", "details")}, "error"),
	}
}

func contractParameter(name, where string, required bool, property schema, description string) schema {
	return schema{"name": name, "in": where, "required": required, "schema": property, "description": description}
}

func contractParameters(route agentRoute) []schema {
	params := []schema{}
	for segment := range strings.SplitSeq(route.path, "/") {
		if strings.HasPrefix(segment, "{") {
			name := strings.Trim(segment, "{}")
			description := "Resource ID from the API."
			if name == "user_id" {
				description = "Accepted friend ID or me for the owner's calendar."
			}
			property := kind("string")
			if name == "day" {
				property["format"] = "date"
				description = "Date interpreted in the owner's timezone."
			}
			params = append(params, contractParameter(name, "path", true, property, description))
		}
	}
	for _, name := range route.queries {
		switch name {
		case "from", "to":
			params = append(params, contractParameter(name, "query", true, dateTime(), "RFC 3339 boundary of a half-open range up to 31 days."))
		case "limit":
			params = append(params, contractParameter(name, "query", false, schema{"type": "integer", "default": 50, "minimum": 1, "maximum": 100}, "Items per page."))
		case "cursor":
			params = append(params, contractParameter(name, "query", false, kind("string"), "Opaque next_cursor from the previous page using the same filters."))
		case "status":
			params = append(params, contractParameter(name, "query", false, stringEnum("pending", "confirmed", "rejected", "withdrawn", "expired", "cancelled"), "Filter by booking status."))
		case "direction":
			params = append(params, contractParameter(name, "query", false, stringEnum("incoming", "outgoing"), "Filter by the owner's booking role."))
		}
	}
	if route.input != nil {
		params = append(params, contractParameter("Idempotency-Key", "header", true,
			schema{"type": "string", "minLength": 16, "maxLength": 128, "pattern": "^[ -~]+$"},
			"Use a new key for each intent. Reuse the exact key and input when retrying."))
	}
	return params
}

func contractContent(value schema) schema {
	return schema{"application/json": schema{"schema": value}}
}

func contractInput(route agentRoute) schema {
	in := reflectSchema(route.input)
	in["additionalProperties"] = false
	switch route.operation {
	case "proposals", "availability":
		field, value := "kind", "change"
		if route.operation == "availability" {
			field, value = "mode", "custom"
		}
		in["if"] = schema{"properties": schema{field: schema{"const": value}}}
		in["then"] = schema{"required": []string{"start", "end"}}
	case "notifications/read":
		in["oneOf"] = []schema{
			{"required": []string{"id"}, "properties": schema{"id": schema{"minLength": 1}, "all": schema{"const": false}}},
			{"required": []string{"all"}, "properties": schema{"all": schema{"const": true}, "id": schema{"const": ""}}},
		}
	}
	return in
}

func agentOpenAPI() schema {
	paths := map[string]schema{}
	for _, route := range agentRoutes() {
		if paths[route.path] == nil {
			paths[route.path] = schema{}
		}
		response := func(description string, body schema) schema {
			return schema{"description": description, "content": contractContent(body)}
		}
		responses := schema{"200": response("Success", object(schema{"data": reference(route.output),
			"request_id": kind("string")}, "data", "request_id"))}
		for _, status := range []int{400, 401, 403, 404, 409, 429, 500, 503} {
			responses[strconv.Itoa(status)] = response(http.StatusText(status), reference("Error"))
		}
		responses["429"].(schema)["headers"] = schema{"Retry-After": schema{"schema": kind("integer")}}
		op := schema{"x-dateme-scope": route.scope, "parameters": contractParameters(route), "responses": responses}
		if route.input != nil {
			op["requestBody"] = schema{"required": true, "content": contractContent(contractInput(route))}
		}
		paths[route.path][strings.ToLower(route.method)] = op
	}
	return schema{
		"openapi": "3.1.1", "info": schema{"title": "DateMe Agent API", "version": productVersion},
		"servers": []schema{{"url": "https://dateme.example/api/v1", "description": "Replace with the API base URL from DateMe Settings."}},
		"paths":   paths, "security": []schema{{"bearerAuth": []string{}}},
		"components": schema{"schemas": contractSchemas(),
			"securitySchemes": schema{"bearerAuth": schema{"type": "http", "scheme": "bearer"}}},
	}
}
