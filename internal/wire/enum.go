package wire

import (
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

type enum interface {
	~int32
	Descriptor() protoreflect.EnumDescriptor
	Number() protoreflect.EnumNumber
}

func prefix(d protoreflect.EnumDescriptor) string {
	zero := string(d.Values().ByNumber(0).Name())
	return strings.TrimSuffix(zero, "UNSPECIFIED")
}

func EnumText[E enum](e E) string {
	d := e.Descriptor()
	value := d.Values().ByNumber(e.Number())
	if value == nil || e.Number() == 0 {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(string(value.Name()), prefix(d)))
}

func EnumOf[E enum](text string) E {
	var zero E
	if text == "" {
		return zero
	}
	d := zero.Descriptor()
	value := d.Values().ByName(protoreflect.Name(prefix(d) + strings.ToUpper(text)))
	if value == nil {
		return zero
	}
	return E(value.Number())
}

var eventResources = []string{
	"sign_in_policy", "sign_in", "api_key", "email_provider", "abuse_rules", "social_provider", "oidc_client",
	"webhook_endpoint", "signing_key", "email_message", "security_events", "personal_token", "mcp_connection",
	"encryption_key",
}

func EventTypeText(t emailauthnv1.EventType) string {
	text := EnumText(t)
	for _, resource := range eventResources {
		if rest, found := strings.CutPrefix(text, resource+"_"); found {
			return resource + "." + rest
		}
	}
	resource, rest, found := strings.Cut(text, "_")
	if !found {
		return text
	}
	return resource + "." + rest
}

func EventTypeOf(text string) emailauthnv1.EventType {
	return EnumOf[emailauthnv1.EventType](strings.Replace(text, ".", "_", 1))
}
