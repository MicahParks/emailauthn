let response = client
    .social_identities
    .list_social_identities(
        v1::ListSocialIdentitiesRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let social_identities = response.social_identities;
