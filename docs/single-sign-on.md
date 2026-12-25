# Single sign-on

People can sign in to Guildhall through your organisation's identity provider, over OpenID Connect. The same provider can sign them in to Ludus. You need any provider that sends an ID token with a verified email, such as Keycloak, Authentik or Entra ID.

Most people need only the first part. Guildhall makes a Ludus user for whoever launches a Range and works with it for them, with the admin key you entered, so learners never sign in to Ludus. The second part is for staff who work in Ludus itself.

## Guildhall

1. At the provider, register an application with the redirect URL `<GUILDHALL_URL>/api/oidc/callback`. Note its client ID and secret. The provider's **issuer** is the address in front of `/.well-known/openid-configuration`.
2. Give Guildhall the settings. The comments in [`.env.example`](../.env.example) say what each one does.

   ```bash
   OIDC_ISSUER=https://sso.example.com/realms/example
   OIDC_CLIENT_ID=guildhall
   OIDC_CLIENT_SECRET=...
   OIDC_ALLOWED_DOMAIN=example.com     # or OIDC_ALLOWED_GROUP: who gets an account at the first sign-in
   OIDC_ADMIN_GROUP=guildhall-admins   # optional
   ```

3. Restart Guildhall. The sign-in page now has a button for single sign-on. Passwords go on working beside it.

The groups need a `groups` claim in the ID token, a list of names. Most providers send none until you add it to the application.

**Who a person is.** Guildhall knows them by the provider's own number for them, never by the email alone. Someone who had an account here before connects it once: an Admin presses **Allow SSO link** for them on People, or invites them. Their password and API keys end with that. Only the first Admin's account, made with the setup token, keeps its password, as the way in when the provider is away.

## Ludus, for staff

Ludus signs people in on its web page, which is part of Ludus Pro and Enterprise. It finds their account by the email the provider sends.

**Decide who gets this.** In their own account at Ludus a person reads the whole design of their Ranges, flags included, and works past Guildhall's limits. So it is for people you would also give a Ludus key, and they can no longer sit an Exam with a Range Unit.

### Connect Ludus to the provider

1. At the provider, register a second application with the redirect URL `https://<ludus-server>:8080/api/oauth2-redirect`.
2. On the Ludus server, look into `/opt/ludus/config.yml`. `sso_require_existing_user` must be `true` or absent. With `false`, Ludus makes a second user for everyone who signs in, beside the one Guildhall works with.
3. Open Ludus's own settings page for a moment. The restart ends deploys that are running, so wait for those first.

   ```bash
   systemctl set-environment LUDUS_ENABLE_SUPERADMIN=ill-be-careful
   systemctl restart ludus
   ```

4. Open `https://<ludus-server>:8080/admin` and sign in as `root@ludus.internal`. The password is the whole content of `/opt/ludus/install/root-api-key`.
5. Press the gear beside **users**, then **Options** and **OAuth2**. Turn it on and add the provider **OpenID Connect** with the client ID, the secret, and the authorization, token and user info addresses. All three are in the provider's `/.well-known/openid-configuration`. Save.
6. Close the page again:

   ```bash
   systemctl unset-environment LUDUS_ENABLE_SUPERADMIN
   systemctl restart ludus
   ```

[Ludus's own page on SSO](https://docs.ludus.cloud/docs/administration/sso) has pictures of these steps.

### Give a person one Ludus user for both

Do this before they launch their first Range.

1. As a Ludus admin, make their Ludus user, with the email exactly as the provider sends it, capitals too, and without `--admin`:

   ```bash
   ludus users add --name "Alice Example" --userid alice --email alice@example.com
   ```

2. In Guildhall, open **People**, press **Link existing** for them and enter `alice`.

From then on the Ranges they launch in Guildhall belong to `alice`, and they see them when they sign in to Ludus. Guildhall never makes them another Ludus user.

If they launched a Range before, they already have a Ludus user that Guildhall made. Nobody can sign in to that one, and Ludus has no way to change its email. When they no longer need their Ranges, press **Disable** and **Delete Ludus user and Ranges** on People. Once their row shows no Ludus user any more, **Enable** them again and link the new one.

### Why an address alone cannot take over an account

- In Guildhall, an Admin chooses which Ludus user belongs to whom. No email decides it.
- Ludus takes only an email the provider has verified, and only for a Ludus user that is there. After the first sign-in it holds to that identity. If the address later goes to someone else at the provider, Ludus refuses them.
- Until that first sign-in, whoever has the address at the provider gets the account. So make the Ludus user when the person is ready to use it.

### When someone leaves

1. Disable them at the provider. They cannot sign in anew from then on, here or in Ludus.
2. **Disable** them on People. That ends their Guildhall logins at once.
3. On People, press **Destroy Ranges and unlink**.
4. Delete their Ludus user in Ludus. Only that ends a Ludus login that is open: it lasts up to 7 days, even once the provider refuses them and their key is replaced. Guildhall never deletes a Ludus user you linked.

## Without a provider

Leave the `OIDC_` settings out. People sign in with a password, and Guildhall makes each one's Ludus user with its admin key, as [Connect Ludus](ludus.md) says.

## If it does not work

| You see | Do this |
|---|---|
| Guildhall: "not linked to your single sign-on" | [Allow the link](troubleshooting.md#single-sign-on-answers-not-linked-to-your-single-sign-on) for them |
| Ludus: "SSO requires an existing Ludus account with a matching email address" | make their Ludus user, or compare its email with the one the provider sends, and see that the provider marks it as verified |
| Ludus: "Failed to authenticate", "Value must be unique" | another identity with this address signed in before. If the account is this person's, destroy its Ranges, delete the Ludus user and make it again |
| People: "another person is already linked to that Ludus user" | one Ludus user is one person's. Make a second one |
