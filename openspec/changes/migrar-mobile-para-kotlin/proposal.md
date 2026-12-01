## Why

O app mobile atual é Expo/React Native em JavaScript. A issue 17 pede reescrevê-lo em Kotlin nativo e publicá-lo na Play Store. O repositório é um projeto de estudo, e o app nativo é a oportunidade de aprender Android moderno (Compose, Hilt, Keystore, BiometricPrompt) contra uma API que já está estável e já expõe rotas próprias para cliente nativo (`/api/auth/mobile/*`).

## What Changes

- Novo módulo `android/` no monorepo, em Kotlin, com Jetpack Compose, ViewModel/StateFlow, Retrofit/OkHttp, kotlinx.serialization, DataStore + Keystore, BiometricPrompt, Hilt e testes com JUnit/MockWebServer/Compose test.
- Paridade funcional completa com as 10 telas atuais: login, cadastro, dashboard (hoje), registro de ponto, histórico com exportação, jornada, usuários, importação de planilha, ajustes de ponto e dias fora da jornada.
- Sessão nativa: access token em memória/armazenamento protegido, refresh rotativo guardado cifrado, renovação única concorrente com no máximo uma repetição após 401, login biométrico por credencial de aparelho.
- Pipeline de publicação: build AAB assinado, CI Android, faixa de teste interno da Play Store, ficha da loja, política de privacidade e declaração de segurança de dados.
- Um "hello world" assinado é enviado ao teste interno logo no início, para validar a esteira de publicação antes do código de produto.
- **BREAKING**: ao atingir a paridade, `mobile/` (Expo) e o Expo Web (`dist-web`) são removidos. O iOS deixa de ser suportado. O cleartext HTTP (`usesCleartextTraffic`) deixa de existir: o app novo só fala HTTPS.
- O backend Go **não muda**: nenhuma rota, contrato ou regra de domínio é alterada. Saldo, jornada e saída prevista continuam calculados pela API; o app apenas formata.

## Capabilities

### New Capabilities

- `android-session-auth`: login, cadastro, sessão com refresh rotativo, logout e login biométrico no app Android.
- `android-work-tracking`: dashboard do dia, registro de ponto, histórico com exportação e visão da jornada no app Android.
- `android-management`: usuários, importação de planilha, ajustes de ponto e dias fora da jornada para ADMIN/MANAGER no app Android.
- `android-distribution`: build assinado, CI e publicação do app na Play Store.

### Modified Capabilities

Nenhuma. Não existem specs em `openspec/specs/` e o comportamento da API não muda.

## Impact

- Código novo: `android/` (app Kotlin), workflow de CI Android em `.github/workflows/`.
- Código removido no fim: `mobile/`, referências ao Expo em `CLAUDE.md`, `Dockerfile` do mobile, README, hook do Lefthook e job de CI do mobile, se existirem.
- Backend, frontend web e Nginx: sem alteração.
- Dependências externas: conta de desenvolvedor Google Play (taxa única), keystore de assinatura (guardado fora do repositório), Play App Signing.
- Fora de escopo: iOS, Kotlin Multiplatform, mudanças na API, novas funcionalidades além da paridade.
