+++
title = "OIDC SSO"
weight = 150
+++

# OIDC Single Sign On

listmonk supports single sign-on with OIDC (OpenID Connect). Any standards compliant OIDC provider can be configured in **Settings → Security → OIDC**. Copy the **Redirect URL for OAuth provider** shown there. Use that exact URL when registering the client, including any configured root path.

## User auto-creation

If **Settings → Security → OIDC → Auto-create users from SSO** is turned on, when users log in via OIDC, an account is auto-created if an existing account is not found (based on the OIDC e-mail ID). If role mapping is enabled, newly created users (on first OIDC login) can be auto-assigned roles mapped to OIDC claims.

## Sign out of the provider

Enable **OIDC RP-initiated logout** in **Settings → Security** to redirect to the provider's logout endpoint when logging out of an OIDC session, if the provider supports OIDC logout. This option is disabled by default.

Register `https://listmonk.yoursite.com/admin/login` (including any configured root URL path) as an allowed post-logout redirect URI with the provider.

---

## Tutorials

Tutorials for configuring listmonk SSO with popular OIDC providers. Choose [Keycloak](#keycloak), [Authentik](#authentik) or [Google Workspace](#google-workspace). For each provider, finish the setup under **Settings → Security → OIDC** in listmonk.

1. Enable **OIDC SSO**.
2. **Provider name**: Set a name to show on the listmonk login form, eg: `Login with OrgName`.
3. Enter the **Client ID** and **Client Secret** from the provider.
4. [**Auto-create users from SSO**](#user-auto-creation): (Optional) Enable to automatically create users who don't exist.
5. **Default user role**: (Required if auto-create enabled) Select role for new users.

## Keycloak

Keycloak configuration for listmonk SSO integration.

### 1. Create a new client in Keycloak

In the Keycloak admin, use an existing realm, or create a new realm. Create a new client in `Clients → Create`.

| Setting | Value |
| --- | --- |
| Client type | `OpenID Connect` |
| Client ID | `listmonk` (or any preferred name) |
| Name | Optional, for example `listmonk SSO` |
| Client authentication and Authorization | On |
| Authentication flow | Enable **Standard Flow** and **Direct Access grants** |
| Root URL | Copy the **Redirect URL for OAuth provider** value from listmonk **Settings → Security → OIDC**. It will look like `https://listmonk.yoursite.com/auth/oidc`. |
| Valid redirect URIs | Same as the Root URL above |
| Valid post logout redirect URIs | The listmonk login URL if using provider logout |

After the client creation steps above, go to the client's `Credentials` tab and copy the `Client Secret`.

### 2. Configure listmonk {#2-configure-listmonk}

Follow the [listmonk setup steps](#tutorials) with the Keycloak client credentials.

**Provider URL**: `https://keycloak.yoursite.com/realms/{realm}` (replace `{realm}` with the chosen realm name). This URL is as of v26.3 and may differ across Keycloak versions.

---

## Authentik

Authentik configuration for listmonk SSO integration.

### 1. Create a new OIDC provider in Authentik

In the Authentik admin interface, create a new OIDC provider for listmonk.

| Setting | Value |
| --- | --- |
| Name | `listmonk` (or any preferred name) |
| Signing key | `authentik Self-signed Certificate` |
| Client type | `Confidential` |
| Client ID | `listmonk` (or any preferred name) |
| Redirect URIs | The redirect URL from listmonk |

After creating the provider, copy the **Client Secret**.

### 2. Create an application in Authentik

Create a new application and connect it to the newly created provider.

| Setting | Value |
| --- | --- |
| Name | `listmonk` (or any preferred name) |
| Slug | `listmonk` (or any preferred slug) |
| Provider | Select the OIDC provider created in the previous step |

### 3. Configure listmonk {#3-configure-listmonk}

Follow the [listmonk setup steps](#tutorials) with the Authentik client credentials.

**Provider URL**: `https://authentik.yoursite.com/application/o/{slug}/` (replace `{slug}` with the application's slug)

---

## Google Workspace

Google Workspace (Google Cloud) configuration for listmonk SSO integration.

### 1. Create a new OIDC provider in Google Cloud Console / Google Workspace

In the Google Cloud Console interface, create a new Project.

- **Project Settings**:
    - **Project name**: `Listmonk` (or any preferred name)
- **Branding Settings**:
    - **App name**: `Listmonk` (or any preferred name, this will be visible to the users.)
    - **Authorised domains**: `listmonk.example.com` (or domains that your instance is available on.)

After creating the project, go to **Clients**.

### 2. Create a client in the project

Create a new client and configure it.

| Setting | Value |
| --- | --- |
| Application type | `Web application` |
| Name | `listmonk` (or any preferred name) |
| Authorised JavaScript origins | The origin of your instance, for example `https://listmonk.example.com` |
| Authorised redirect URIs | The redirect URL from listmonk, for example `https://listmonk.example.com/auth/oidc` |

Hit save and note the Client ID and Client Secret.

### 3. Configure listmonk {#3-configure-listmonk_1}

Follow the [listmonk setup steps](#tutorials) with the Google client credentials.

**Provider URL**: `https://accounts.google.com` (select Google to Auto-Fill)
