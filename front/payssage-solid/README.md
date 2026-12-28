# Payssage em Solid

Home em Solid 2 e Tailwind CSS 4 com o tema de `@trieoh/ui-solid`. A aplicação React em `front/payssage` permanece independente.

Na raiz do repositório, execute `bun install` e `bun payssage-solid dev`. Abra http://localhost:3002.

## Autenticação

Copie `.env.example` para `.env`, informe o ID do projeto Payssage no IdentityX e defina `AUTH_SESSION_PASSWORD` com pelo menos 32 caracteres aleatórios. Em produção, configure esse valor como segredo do Worker. Para testar com o IdentityX local, inicie `just run identityx` na raiz do repositório.

Acesse `/auth` para entrar, criar conta ou recuperar a senha. O Worker atende `/auth/bff` e mantém a sessão em cookie HttpOnly. O cadastro consulta os documentos publicados para o projeto. As rotas `/auth/verify` e `/auth/reset` recebem os links de e-mail. Para login social, cadastre a URL de retorno `/auth/$provider/callback` do ambiente no provedor correspondente.

O painel em `/admin` permite alternar entre a conta pessoal e organizações, consultar carteiras em `/admin/wallets` e sair pela página `/admin/account`. Os parâmetros `org` e `wallet` preservam a seleção na URL.

## Terminal

O terminal monta comandos cURL para as rotas do Payssage e mostra exemplos parciais de resposta. Executar o comando copiado pode alterar dados. Para testes, use uma carteira sandbox. A página não solicita credenciais nem envia operações à API. Para testar a navegação, use Ctrl K ou ⌘ K, filtre uma operação e navegue com as setas. Enter leva o foco ao comando e Esc limpa a busca.

- `src/Document.tsx` aplica o tema antes da primeira pintura. O controle em `src/shared/lib/theme.ts` respeita o sistema e salva a escolha local.
- `src/App.tsx` configura o TanStack Router. A rota `src/routes/index.tsx` carrega a home.
- `src/features/home/operations.ts` reúne os exemplos, as respostas fictícias e a montagem dos comandos.
- `src/features/home/Terminal.tsx` controla busca, cópia e exibição das respostas.
- `src/features/home/CoinBackground.tsx` controla o canvas e respeita a preferência de movimento reduzido.
- `src/features/home/coin.ts` calcula o relevo a partir de `public/giro.svg`, também usado no cabeçalho e na aba.

Para validar, execute `bun run --filter payssage-solid` com cada um dos scripts `test`, `tsc`, `check` e `build`.

O build gera o cliente em `dist/client` e o Worker em `dist/payssage_solid`. Os testes de contrato leem os arquivos `spec.yml` do backend em `api/payssage/internal/features`.
