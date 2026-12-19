use emailauthn::{DEFAULT_WEBHOOK_TOLERANCE, EventType, WebhookError, verify_webhook};

let status = match verify_webhook(secret, signature_header, body, DEFAULT_WEBHOOK_TOLERANCE) {
    Ok(event) => {
        if event.r#type == Some(EventType::UserCreated.into()) {
            println!("{:?} {:?}", event.end_user, event.email);
        }
        204
    }
    Err(WebhookError::InvalidSignature(_)) => 400,
    Err(err) => return Err(err.into()),
};
