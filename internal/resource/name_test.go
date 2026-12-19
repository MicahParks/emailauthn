package resource

import (
	"strings"
	"testing"
	"uuid"
)

func TestParse(t *testing.T) {
	project := uuid.NewV7()
	user := uuid.NewV7()
	tests := map[string]struct {
		pattern string
		name    string
		want    []string
		wantErr bool
	}{
		"user":                 {pattern: User, name: "projects/" + project.String() + "/users/" + user.String(), want: []string{project.String(), user.String()}},
		"capitals":             {pattern: User, name: "users/" + strings.ToUpper(user.String()), wantErr: true},
		"one capital":          {pattern: User, name: "projects/" + project.String() + "/users/0190a5b2-7c3D-7e4f-8a1b-2c3d4e5f6a7b", wantErr: true},
		"lowercase literal":    {pattern: User, name: "projects/" + project.String() + "/users/0190a5b2-7c3d-7e4f-8a1b-2c3d4e5f6a7b", want: []string{project.String(), "0190a5b2-7c3d-7e4f-8a1b-2c3d4e5f6a7b"}},
		"braces":               {pattern: User, name: "projects/" + project.String() + "/users/{" + user.String() + "}", wantErr: true},
		"URN":                  {pattern: User, name: "projects/" + project.String() + "/users/urn:uuid:" + user.String(), wantErr: true},
		"no hyphens":           {pattern: User, name: "projects/" + project.String() + "/users/" + strings.ReplaceAll(user.String(), "-", ""), wantErr: true},
		"user session":         {pattern: UserSession, name: "projects/" + project.String() + "/users/" + user.String() + "/sessions/" + user.String(), want: []string{project.String(), user.String(), user.String()}},
		"one brace":            {pattern: User, name: "projects/" + project.String() + "/users/{" + user.String(), wantErr: true},
		"URN in capitals":      {pattern: User, name: "projects/" + project.String() + "/users/URN:UUID:" + user.String(), wantErr: true},
		"trailing newline":     {pattern: User, name: "projects/" + project.String() + "/users/" + user.String() + "\n", wantErr: true},
		"no session ID":        {pattern: UserSession, name: "projects/" + project.String() + "/users/" + user.String() + "/sessions/", wantErr: true},
		"project user":         {pattern: User, name: "projects/" + project.String() + "/users/" + user.String(), want: []string{project.String(), user.String()}},
		"singleton":            {pattern: Branding, name: "projects/" + project.String() + "/branding", want: []string{project.String()}},
		"template copy":        {pattern: TemplateCopy, name: "projects/" + project.String() + "/templateCopies/en.sign_in", want: []string{project.String(), "en.sign_in"}},
		"wrong collection":     {pattern: User, name: "projects/" + project.String() + "/sessions/" + user.String(), wantErr: true},
		"malformed ID":         {pattern: User, name: "projects/" + project.String() + "/users/abc", wantErr: true},
		"removed environment":  {pattern: User, name: "projects/" + project.String() + "/environments/test/users/" + user.String(), wantErr: true},
		"removed organization": {pattern: Project, name: "organizations/" + user.String() + "/projects/" + project.String(), wantErr: true},
		"member":               {pattern: Member, name: "projects/" + project.String() + "/members/" + user.String(), want: []string{project.String(), user.String()}},
		"too short":            {pattern: User, name: "projects/" + project.String(), wantErr: true},
		"trailing segment":     {pattern: User, name: "projects/" + project.String() + "/users/" + user.String() + "/", wantErr: true},
		"empty":                {pattern: User, name: "", wantErr: true},
		"flow":                 {pattern: Flow, name: "projects/" + project.String() + "/flows/" + user.String(), want: []string{project.String(), user.String()}},
		"sign-in":              {pattern: SignIn, name: "signIns/" + user.String(), want: []string{user.String()}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ids, err := Parse(tc.pattern, tc.name)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("Parse succeeded with %v", ids)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(ids) != len(tc.want) {
				t.Fatalf("Parse returned %d IDs, want %d", len(ids), len(tc.want))
			}
			for i, id := range ids {
				if id.Text != tc.want[i] {
					t.Fatalf("ID %d = %q, want %q", i, id.Text, tc.want[i])
				}
			}
			args := make([]any, len(ids))
			for i, id := range ids {
				args[i] = id.Text
			}
			if got := Format(tc.pattern, args...); got != tc.name {
				t.Fatalf("Format = %q, want %q", got, tc.name)
			}
		})
	}
}
