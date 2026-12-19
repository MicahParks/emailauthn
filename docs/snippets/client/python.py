import os

import emailauthn

client = emailauthn.Client(
    api_key=os.environ["EMAILAUTHN_API_KEY"],
    base_url=os.environ["EMAILAUTHN_BASE_URL"],
)
