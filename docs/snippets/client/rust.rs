use emailauthn::{Client, v1};

let client = Client::new(
    std::env::var("EMAILAUTHN_API_KEY")?,
    std::env::var("EMAILAUTHN_BASE_URL")?,
)?;
