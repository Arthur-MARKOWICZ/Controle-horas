# Tasks

## 1. Esteira de publicação (hello world)

- [x] 1.1 Criar o projeto `android/` (Kotlin, Compose, Hilt, `minSdk` definido) e verificar que `./gradlew assembleDebug` compila
- [x] 1.2 Configurar assinatura de release por variáveis de ambiente, com keystore fora do repositório, e verificar que `./gradlew bundleRelease` gera um AAB assinado
- [x] 1.3 Configurar `API_BASE_URL` por build e `networkSecurityConfig` sem texto claro em release, e verificar com um teste que release rejeita `http://`
- [ ] 1.4 Criar o job de CI Android (build, lint, testes unitários) e verificar que ele passa num push
- [ ] 1.5 Criar a conta Google Play, enviar o hello world ao teste interno e verificar a instalação em um aparelho de teste
- [x] 1.6 Documentar build, assinatura e CI em `ai-docs/` e atualizar `CLAUDE.md` com os comandos do `android/`, e verificar que os comandos documentados rodam como escritos

## 2. Núcleo de rede e sessão

- [x] 2.1 Implementar o cliente Retrofit/OkHttp com envelope `{ success, message, data }` e mapeamento de erros, e verificar com MockWebServer sucesso, erro de domínio e erro JSON em download
- [x] 2.2 Implementar o armazenamento cifrado (DataStore + Keystore) do refresh token e do usuário, e verificar com teste instrumentado que nada é gravado em texto claro
- [x] 2.3 Implementar o `Authenticator` com refresh único concorrente e uma repetição, e verificar com teste que três 401 paralelos geram um refresh
- [x] 2.4 Implementar login, cadastro, restauração de sessão e logout (com limpeza local mesmo sem rede), e verificar com testes de ViewModel espelhando `AuthContext.test.js`
- [x] 2.5 Implementar as telas de login e cadastro em Compose e verificar com Compose test erro de credenciais e navegação

## 3. Biometria

- [ ] 3.1 Implementar a chave do Keystore e o `BiometricPrompt` para guardar e ler o segredo da credencial, e verificar a invalidação quando a biometria muda
- [x] 3.2 Implementar ativação, login biométrico e revogação no logout, e verificar com testes espelhando `localCredentialsService.test.js` (e-mail divergente, credencial invalidada, 401)
- [ ] 3.3 Integrar a biometria na tela de login, ocultando-a quando indisponível, e verificar em aparelho real ou emulador com biometria

## 4. Acompanhamento de ponto

- [x] 4.1 Implementar o dashboard do dia com os campos da API, estados de jornada e avisos de feriado, e verificar com testes de UI para `PAUSE_OR_EXIT`, `RESUME` e feriado
- [x] 4.2 Implementar o registro de ponto com tratamento de 409 e verificar com MockWebServer o recarregamento do dashboard
- [x] 4.3 Implementar o histórico paginado com datas em `pt-BR` e `America/Sao_Paulo`, e verificar com testes de formatação e de paginação
- [x] 4.4 Implementar exportação do histórico (Excel e PDF) com compartilhamento, e verificar o download autenticado e o erro JSON
- [x] 4.5 Implementar a tela de jornada (carga diária e dias da escala) e verificar que a atualização reflete o recálculo da API

## 5. Gestão

- [x] 5.1 Implementar a navegação por papel e verificar que um usuário comum não vê as telas de gestão
- [x] 5.2 Implementar a tela de usuários (listar, criar, editar, gestor, desativar e reativar) e verificar as respostas de recusa da API
- [x] 5.3 Implementar importação e modelos de planilha e verificar resumo, erros por linha e arquivo grande demais
- [x] 5.4 Implementar ajustes de ponto (criar, editar, excluir, recalcular) e verificar com testes de ViewModel
- [x] 5.5 Implementar dias fora da jornada paginados com estado vazio e verificar com teste de UI

## 6. Paridade, publicação e aposentadoria do Expo

- [ ] 6.1 Percorrer cada uma das 10 telas contra o app Expo e registrar o resultado em uma lista de paridade, e verificar que todos os itens estão marcados
- [ ] 6.2 Preencher ficha da loja, política de privacidade e declaração de segurança de dados, e verificar que a Play Console não aponta pendências
- [ ] 6.3 Cumprir os requisitos de teste vigentes da Play Console, publicar em produção e verificar a instalação pela loja
- [ ] 6.4 Remover `mobile/`, Expo Web, job de CI e hooks do Expo e atualizar `CLAUDE.md` e README, e verificar que CI e `npm run hooks:run` passam sem o mobile

## Workflow follow-up

- Arquivar a change depois da revisão e da publicação em produção.
