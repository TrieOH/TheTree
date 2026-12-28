# Payssage em Solid

Home em Solid 2 e Tailwind CSS 4 com o tema de `@trieoh/ui-solid`. A aplicação React em `front/payssage` permanece independente.

Na raiz do repositório, execute `bun install` e `bun payssage dev`. Abra http://localhost:3002.

O terminal monta comandos cURL para as rotas do Payssage e mostra exemplos parciais de resposta. Executar o comando copiado pode alterar dados. Para testes, use uma carteira sandbox. A página não solicita credenciais nem envia operações à API. Para testar a navegação, use Ctrl K ou ⌘ K, filtre uma operação e navegue com as setas. Enter leva o foco ao comando e Esc limpa a busca.

- `src/Document.tsx` aplica o tema antes da primeira pintura. O controle em `src/shared/lib/theme.ts` respeita o sistema e salva a escolha local.
- `src/App.tsx` configura o TanStack Router. A rota `src/routes/index.tsx` carrega a home.
- `src/features/home/operations.ts` reúne os exemplos, as respostas fictícias e a montagem dos comandos.
- `src/features/home/Terminal.tsx` controla busca, cópia e exibição das respostas.
- `src/features/home/CoinBackground.tsx` controla o canvas e respeita a preferência de movimento reduzido.
- `src/features/home/coin.ts` calcula o relevo a partir de `public/giro.svg`, também usado no cabeçalho e na aba.

Para validar, execute `bun run --filter payssage-solid` com cada um dos scripts `test`, `tsc`, `check` e `build`.

O build gera o site em `dist/client`. Os testes de contrato leem os arquivos `spec.yml` do backend em `api/payssage/internal/features`.
