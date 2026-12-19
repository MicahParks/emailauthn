use emailauthn::buffa_types::FieldMask;

let updated = client
    .groups
    .update_group(v1::UpdateGroupRequest {
        group: v1::Group {
            name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c".into()),
            description: Some("Everyone employed by Example.".into()),
            ..Default::default()
        }
        .into(),
        update_mask: FieldMask::from_paths(["description"]).into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let group = updated.group;
