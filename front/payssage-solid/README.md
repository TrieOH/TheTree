# Payssage em Solid

Home em Solid 2 e Tailwind CSS 4 com o tema de `@trieoh/ui-solid`. A aplicação React em `front/payssage` permanece independente.

Na raiz do repositório, execute `bun install` e `bun payssage-solid dev`. Abra http://localhost:3002.

## Autenticação

Copie `.env.example` para `.env`, informe o ID do projeto Payssage no IdentityX e defina `AUTH_SESSION_PASSWORD` com pelo menos 32 caracteres aleatórios. Em produção, configure esse valor como segredo do Worker. Para testar com o IdentityX local, inicie `just run identityx` na raiz do repositório.

Com o backend em Test Mode, defina `VITE_INTENT_TEST_MODE=true` para mostrar o simulador de pagamentos no menu.


Para validar, execute `bun run --filter payssage-solid` com cada um dos scripts `test`, `tsc`, `check` e `build`.

O build gera o cliente em `dist/client` e o Worker em `dist/payssage_solid`. Os testes de contrato leem os arquivos `spec.yml` do backend em `api/payssage/internal/features`.

Para exibir avatares, defina `VITE_STORAGE_URL` no build com a URL pública de mídia do Payssage. Em desenvolvimento, aponte para o bucket local que serve os avatares.
