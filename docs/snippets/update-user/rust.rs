use emailauthn::buffa_types::{FieldMask, Struct};

let updated = client
    .users
    .update_user(v1::UpdateUserRequest {
        user: v1::User {
            name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb".into()),
            custom_claims: Struct::from_fields([("role", "owner")]).into(),
            blocked: Some(true),
            ..Default::default()
        }
        .into(),
        update_mask: FieldMask::from_paths(["custom_claims", "blocked"]).into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = updated.user;
