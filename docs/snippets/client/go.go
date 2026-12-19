import (
	"os"

	"github.com/MicahParks/emailauthn-go"
	emailauthnv1 "github.com/MicahParks/emailauthn-go/gen/emailauthn/v1"
	"google.golang.org/protobuf/proto"
)

client := emailauthn.NewClient(os.Getenv("EMAILAUTHN_API_KEY"), os.Getenv("EMAILAUTHN_BASE_URL"))
