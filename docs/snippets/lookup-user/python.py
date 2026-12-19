from emailauthn.v1.user_service_pb import LookupUserRequest
from protobuf import Oneof

response = client.users.lookup_user(
    LookupUserRequest(key=Oneof("email", "ada@example.com"))
)
user = response.user
