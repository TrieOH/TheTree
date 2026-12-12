# IdentityX SDK — Solid

Solid 2 bindings for the framework-agnostic IdentityX client.

## Installation

```bash
npm install @trieoh/identityx-sdk-ts-solid @trieoh/identityx-sdk-ts solid-js @solidjs/web
```

## Provider

```tsx
import { AuthProvider } from "@trieoh/identityx-sdk-ts-solid";
import "@trieoh/identityx-sdk-ts-solid/styles.css";

export function App() {
  return (
    <AuthProvider>
      <YourRoutes />
    </AuthProvider>
  );
}
```

## Authentication state

```tsx
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";

function Header() {
  const { isAuthenticated, auth } = useAuth();

  return isAuthenticated() ? (
    <button onClick={() => auth.logout()}>Logout</button>
  ) : null;
}
```

The provider accepts `projectId`, `baseURL`, `waitSession` and `fallback`.

## Components

The package exports the Modern components (`ModernAuth`, `ModernSignIn`, `ModernSignUp`,
`ModernForgotPassword`, `ModernResetPassword`, `ModernVerifyEmail`,
`ModernResendVerification`, `ModernSetup`, `ModernProfile` and
`ModernIntrospect`).

```tsx
import { AuthProvider, ModernAuth } from "@trieoh/identityx-sdk-ts-solid";

<AuthProvider projectId="your-project-id">
  <ModernAuth />
</AuthProvider>;
```

The CSS is opt-in so the SDK does not modify global styles without the
application importing `@trieoh/identityx-sdk-ts-solid/styles.css`.

## Compact and custom forms

`ModernAuth` takes `compact` (card-style form, no full-screen chrome) and `components` to swap the building blocks for your own design-system ones. The same overrides apply to every `Modern*` form inside an `AuthUIProvider`.

```tsx
<ModernAuth
  compact
  components={{
    Input: (props) => <MyInput {...props} />, // label, name, type, value, error (string), onInput…
    Button: (props) => <MyButton {...props} />,
    OAuthProviderButton: (props) => <MyProviderButton {...props} />,
  }}
/>
```

`error` on `Input` is the validation message; the default input renders it under the field, so a custom one should too.

With Tailwind 4 and your own tokens, import the sources in the app stylesheet instead of importing the SDK theme.

```css
@import "tailwindcss";
@import "@trieoh/identityx-sdk-ts-solid/sources.css";
```

The SDK bundles its default controls from the private UI library. Consumers do not install the library. Use a stable map of components and read reactive props inside JSX. Wrap multiple forms once or override individual entries on a nested `ModernAuth`.

```tsx
import { AuthUIProvider, ModernAuth, type AuthUIComponents } from "@trieoh/identityx-sdk-ts-solid";

const controls = {
  Heading: (props) => <header><h1>{props.title}</h1><p>{props.subtitle}</p></header>,
  EmailSummary: (props) => (
    <button type="button" onClick={props.onEdit}>{props.email} · Edit</button>
  ),
} satisfies Partial<AuthUIComponents>;

<AuthUIProvider components={controls}>
  <ModernAuth compact card providers={["github", "google"]} icon={false} />
</AuthUIProvider>;
```

Available entries are `Heading`, `EmailSummary`, `Input`, `Button`, `OAuthProviderButton`, `Divider`, `LinkButton`, `Notice` and `DataView` (profile and introspection results). Import the corresponding defaults such as `DefaultButton` to wrap them. Keep non-submit actions as `type="button"`.

Compact sign-in and registration collect email first. Omit `providers` for discovery or pass an empty array to hide social login. Use `initialView`, `class`, `align`, `background`, `icon`, `backLink` and `backLinkPosition` to compose the page. For custom flows, use `useAuth().auth` directly. Set `locale="en"` on `ModernAuth` or `AuthUIProvider` to use English throughout the forms, including validation. The default remains `pt-BR` for existing apps. API error messages come from the server.

Override the page copy per view without replacing the heading renderer. Field labels and validation messages still use the built-in language unless handled by custom controls.

```tsx
<ModernAuth labels={{
  signin: { title: "Acesse sua conta", subtitle: "Use o e-mail do trabalho" },
  signup: { toggleLabel: "Já tem cadastro?", toggleAction: "Entrar" },
}} />
```

## Packaging in this repository

A Solid 2 consumer imports the package by name. No SDK-specific Vite alias or TypeScript path is required. Use the stylesheet imports above with Tailwind 4.

The workspace package exports source files for live editing. Run `pnpm -C sdk/ts/identityx-solid build` followed by `pnpm -C sdk/ts/identityx-solid pack --pack-destination /tmp` from the repository root. pnpm applies `publishConfig.exports` and resolves catalog versions. Publish the resulting tarball with `npm publish /tmp/trieoh-identityx-sdk-ts-solid-0.18.0.tgz --access public` after testing.

## Interactive demos

Inside an `AuthProvider`, set `preview` to a callback for a local demo. The form still validates fields. It skips provider discovery, redirects and API submissions. Pass the providers to display explicitly. The callback receives only `signin`, `signup`, `forgot-password`, `github` or `google`. Existing session restoration by the enclosing provider is independent.

```tsx
<ModernAuth compact locale="en" providers={["github"]} preview={setDemoResult} />
```
