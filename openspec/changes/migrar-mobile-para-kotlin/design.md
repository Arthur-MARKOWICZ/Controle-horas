# Design

## Context

Veja `proposal.md` para a motivação. O app Expo atual tem cerca de 2.000 linhas e fala com a API Go por `axios`, com interceptor de refresh único (`mobile/src/services/api.js`), tokens no `SecureStore` e biometria por credencial de aparelho com segredo protegido por autenticação (`localCredentialsService.js`). O backend já expõe `/api/auth/mobile/*` e não muda. Cálculos de saldo, jornada e saída prevista ficam na API; o cliente só formata.

## Goals / Non-Goals

**Goals:**
- App Kotlin nativo com paridade total das 10 telas, publicado na Play Store.
- Mesma semântica de sessão do app atual, reescrita com APIs nativas.
- Esteira de publicação validada cedo, antes do código de produto.

**Non-Goals:**
- iOS, Kotlin Multiplatform, mudanças de API, funcionalidades novas.
- Reaproveitar código JavaScript.

## Decisions

- **UI: Jetpack Compose + Navigation Compose.** Padrão atual do Android; Views seriam código legado. Alternativa descartada: Views/XML.
- **Estado: ViewModel + StateFlow**, um ViewModel por tela, estado imutável exposto como `UiState`. Alternativa: MVI com biblioteca; excessivo para 10 telas.
- **Rede: Retrofit + OkHttp.** O refresh vai num `Authenticator` do OkHttp, que já serializa chamadas e é o ponto natural para "uma renovação compartilhada, uma repetição". Uma `Mutex` evita refresh duplicado quando vários 401 chegam juntos. Alternativa: Ktor, preterido por menos material para estudo em app só Android.
- **JSON: kotlinx.serialization**, com o envelope `{ success, message, data }` modelado uma vez e erros do `apperr` mapeados para uma exceção de domínio, inclusive em downloads (corpo de erro JSON).
- **Tokens: DataStore + cifra AES-GCM com chave no Android Keystore.** `EncryptedSharedPreferences` está deprecado. O access token fica só em memória; apenas o refresh token e os dados do usuário são persistidos. `allowBackup=false` e regras de extração impedem backup de dados sensíveis.
- **Biometria: `BiometricPrompt` com chave do Keystore exigindo autenticação** para cifrar o segredo da credencial. A chave é invalidada quando a biometria muda (`setInvalidatedByBiometricEnrollment`), levando ao fluxo "credencial invalidada" da spec.
- **DI: Hilt.** É o padrão de mercado. O backend usa injeção explícita; aqui o ganho de produtividade e de aprendizado compensa. Alternativa: injeção manual por construtor, viável em 10 telas.
- **Datas: `java.time`** com `America/Sao_Paulo`; datas civis `YYYY-MM-DD` viram `LocalDate` e instantes `Instant`/`ZonedDateTime`. Nenhum cálculo de saldo no cliente.
- **Arquivos: `OkHttp` com cabeçalho Authorization para download em cache + `FileProvider` e `Intent.ACTION_SEND`; importação via `ActivityResultContracts.OpenDocument`.**
- **Estrutura:** módulo `android/` único com pacotes por funcionalidade (`auth`, `worklog`, `history`, `users`, `imports`, `core/network`, `core/storage`). Um módulo Gradle só até haver motivo para dividir.
- **Configuração da API por `buildConfigField`** (`API_BASE_URL`), com `networkSecurityConfig` bloqueando texto claro em release. Debug pode apontar ao emulador (`10.0.2.2`) por um `networkSecurityConfig` só de debug.
- **Testes:** JUnit + MockWebServer para sessão (refresh concorrente, 401, logout), Turbine para fluxos, Compose test para telas críticas. Testes de caracterização da sessão espelham os do app Expo (`AuthContext.test.js`, `localCredentialsService.test.js`).
- **Publicação:** Play App Signing, faixa de teste interno primeiro, AAB por Gradle; keystore de upload fora do repositório, injetado no CI por segredos.

## Risks / Trade-offs

- [Riscos de publicação só aparecem no fim] → "hello world" assinado enviado ao teste interno na primeira tarefa.
- [Reescrita grande numa change só] → tarefas ordenadas por fatia vertical (sessão, núcleo, gestão), cada grupo com seus testes; o app Expo segue operante até a paridade.
- [Perda do iOS] → decisão consciente registrada na proposta.
- [Divergência de comportamento entre os dois apps] → lista de paridade baseada nos fluxos das telas do Expo, verificada tela a tela antes de remover `mobile/`.
- [Contas de desenvolvedor novas exigem período de teste fechado antes da produção] → começar a conta e o teste interno cedo; confirmar o requisito vigente da Play Console na tarefa de publicação.
- [Hilt e Compose têm curva de aprendizado] → aceito, é parte do objetivo de estudo.

## Migration Plan

1. Criar `android/` e publicar o "hello world" assinado no teste interno.
2. Implementar sessão, núcleo e gestão, com o app Expo ainda em uso.
3. Verificar paridade, publicar em produção e só então remover `mobile/`, Expo Web e referências.
4. Rollback: o app Expo permanece no repositório até o passo 3; a API não muda, então não há migração de dados.

## Open Questions

- `minSdk` exato (sugestão: 26, cobre Keystore e BiometricPrompt sem condicionais pesadas).
- Nome final do pacote (hoje `com.controlehoras.app`; manter facilita continuidade, mas a Play Store é um app novo).
- Local da política de privacidade (página no frontend web ou documento hospedado).
