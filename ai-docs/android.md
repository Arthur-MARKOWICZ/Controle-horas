# App Android (Kotlin)

Módulo `android/`: app nativo em Kotlin que substitui o app Expo (`mobile/`). Detalhes de escopo e decisões em `openspec/changes/migrar-mobile-para-kotlin/`.

## Stack

Kotlin, Jetpack Compose + Navigation Compose, Hilt, Retrofit/OkHttp, kotlinx.serialization, DataStore com AES-GCM (chave no Android Keystore). `minSdk` 26, `compileSdk` 37, `targetSdk` 36, pacote `com.controlehoras.app`. Versões em `android/gradle/libs.versions.toml`.

Pacotes por funcionalidade em `app/src/main/kotlin/com/controlehoras/app/`: `core/network`, `core/session`, `core/storage`, `core/biometric`, `auth`, `navigation`, `worklog`, `history`, `schedule`, `more`, `users`, `imports`, `adjustments`, `outsideschedule`.

## Ambiente

- JDK **completo** (com `javac`) 17 ou superior; o CI usa Temurin 21. Um JRE sem compilador não serve.
- Android SDK com `platforms;android-37.0` e `build-tools;36.0.0`. Aponte `ANDROID_HOME` ou crie `android/local.properties` com `sdk.dir=...` (arquivo ignorado pelo git).
- Gradle vem pelo wrapper (`./gradlew`, Gradle 9.7.1). O AGP 9.5 exige Gradle 9.6 ou superior.
- O Compose BOM está fixado em uma versão que compila contra a API 37.0. As versões mais novas pedem a plataforma 37.1; só atualize o BOM depois de instalar essa plataforma e subir o `compileSdk`.

## Comandos

Rode dentro de `android/`.

```bash
./gradlew assembleDebug                  # APK de debug (API em http://10.0.2.2:8080)
./gradlew lintDebug                      # análise estática
./gradlew testDebugUnitTest testReleaseUnitTest   # testes unitários (JVM, Robolectric para Compose)
./gradlew assembleDebugAndroidTest       # compila os testes instrumentados (rodar exige aparelho/emulador)
./gradlew connectedDebugAndroidTest      # roda os instrumentados em aparelho/emulador
./gradlew bundleRelease                  # AAB de release (assinado se as variáveis abaixo existirem)
```

Um teste isolado: `./gradlew testDebugUnitTest --tests '*SessionAuthenticatorTest'`.

## URL da API

| Propriedade (`-P` ou variável de ambiente) | Uso | Padrão |
| --- | --- | --- |
| `API_BASE_URL` | build de release | `https://controle-de-horas.arthurmlopes.systems` |
| `API_BASE_URL_DEBUG` | build de debug | `http://10.0.2.2:8080` (emulador -> API local) |

Os dois valores também podem vir de `android/.env` (copie de `android/.env.example`; o arquivo é ignorado pelo git). Precedência: `-P` do Gradle, variável de ambiente, `.env`.

A URL vira `BuildConfig.API_BASE_URL`. O build de release **falha na configuração** se `API_BASE_URL` não começar com `https://`. Além disso, `network_security_config.xml` proíbe texto claro; só o source set `debug` libera `10.0.2.2` e `localhost`. O app não usa `usesCleartextTraffic`.

## Assinatura de release

O keystore de upload **nunca** entra no repositório (`*.jks` e `*.keystore` estão no `.gitignore`). O Gradle lê tudo do ambiente:

| Variável | Significado |
| --- | --- |
| `ANDROID_KEYSTORE_PATH` | caminho do keystore de upload |
| `ANDROID_KEYSTORE_PASSWORD` | senha do keystore |
| `ANDROID_KEY_ALIAS` | alias da chave |
| `ANDROID_KEY_PASSWORD` | senha da chave |
| `VERSION_CODE` | inteiro crescente a cada envio à Play Store (padrão 1) |
| `VERSION_NAME` | texto exibido (padrão `0.1.0`) |

Sem `ANDROID_KEYSTORE_PATH` o `bundleRelease` ainda roda, mas o AAB sai **sem assinatura** e a Play Console o recusa.

```bash
export ANDROID_KEYSTORE_PATH=$HOME/segredos/controle-horas-upload.jks
export ANDROID_KEYSTORE_PASSWORD=... ANDROID_KEY_ALIAS=upload ANDROID_KEY_PASSWORD=...
VERSION_CODE=3 ./gradlew bundleRelease
# saída: android/app/build/outputs/bundle/release/app-release.aab
```

Para um teste local, gere um keystore descartável fora do repositório (`keytool -genkeypair -keystore /tmp/teste.jks -alias upload -keyalg RSA -keysize 2048 -validity 3650`) e confira com `jarsigner -verify`.

Na Play Store o fluxo é Play App Signing: o keystore acima é só o de **upload**; a Google guarda a chave de assinatura final. Perder o keystore de upload exige o processo de redefinição pelo suporte da Play Console.

## CI

`.github/workflows/android.yml` roda em push e pull request que alterem `android/**`: instala a plataforma 37.0 e executa `assembleDebug lintDebug testDebugUnitTest testReleaseUnitTest`. Não usa segredos de assinatura; o envio à Play Store é manual até existir a conta (tarefa 1.5 da change).

## Testes

- Unitários em `app/src/test` (JUnit, MockWebServer, Turbine, Robolectric + Compose test). Cobrem envelope/erros, `Authenticator` (três 401 paralelos geram um refresh, uma repetição por requisição), armazenamento cifrado, ViewModel de sessão e telas de login/cadastro.
- `app/src/androidTest` exige aparelho ou emulador: `KeystoreSessionStoreTest` confere, com o Keystore real, que nada vai a disco em texto claro.

## Sessão (resumo)

Access token só em memória; refresh token e usuário cifrados em DataStore. `SessionManager.refreshIfStale` serializa o refresh com uma `Mutex`: o `Authenticator` do OkHttp só repete a requisição com o token novo. Refresh recusado pela API apaga a sessão local; falha de rede no refresh mantém o refresh token guardado. Logout revoga na API, mas sempre limpa o armazenamento local.

## Biometria (resumo)

`BiometricVault` (interface) guarda a credencial do aparelho: `KeystoreBiometricVault` usa uma chave AES-GCM do Keystore que exige biometria forte a cada uso e é invalidada quando a biometria muda (`setInvalidatedByBiometricEnrollment`); só o texto cifrado e o par `credentialId`/e-mail vão ao disco. `PromptCipherAuthenticator` mostra o `BiometricPrompt` sobre a `MainActivity` (`FragmentActivity`). `BiometricRepository` implementa ativação (revoga na API se salvar falhar), login (e-mail deve bater; 401 ou credencial invalidada apagam a credencial local) e revogação no logout. Os testes JVM usam `FakeBiometricVault`; o prompt real e a invalidação por mudança de biometria só podem ser verificados em aparelho (tarefas 3.1 e 3.3).

## Gestão (resumo)

Acesso por papel em `navigation/ManagementEntries.kt`, alinhado ao que a API permite (a API continua sendo a autoridade; 403 é definitivo e a mensagem é exibida): Usuários e Dias fora da jornada para ADMIN e MANAGER; Importação (inclui modelos) e Ajustes de ponto para ADMIN. Dentro de Usuários, papel, responsável, desativar e reativar são só de ADMIN; MANAGER cria apenas colaboradores. Diferença para o Expo: lá "Dias fora da jornada" aparecia só para ADMIN, embora a API aceite MANAGER. Importação usa `ActivityResultContracts.OpenDocument` (lê no máximo 2 MB + 1 byte, a API recusa o excedente), multipart com um arquivo; modelos e exportações são salvos em `cache/exports/` e compartilhados pelo `FileProvider` (`core/share/ShareFile.kt`). O seletor de arquivos e o chooser de compartilhamento só se provam em aparelho.

## Justificativas (resumo)

Tela `justifications/` aberta pelo botão "Justificativas" em Mais, para todos os papéis (`Routes.JUSTIFICATIONS`, fora de `managementEntries`). O funcionário envia data, minutos e motivo e acompanha as próprias; ADMIN e MANAGER veem também a fila da equipe e aprovam ajustando os minutos ou rejeitam. A regra (déficit do dia, visibilidade, auto-aprovação do ADMIN raiz) e o cálculo do abono ficam na API; o app só envia e exibe, e o histórico mostra `creditedMinutes` como "Abonado".
