package com.controlehoras.app.core.network

/**
 * Domain error for any failed API interaction. [httpStatus] is null for transport failures
 * (no connection, timeout) so callers can tell "server said no" from "server not reached".
 */
class ApiException(
    val rawMessage: String,
    val httpStatus: Int?,
    cause: Throwable? = null,
) : Exception(translateApiMessage(rawMessage), cause) {
    val isNetworkError: Boolean get() = httpStatus == null
}

const val NETWORK_ERROR_MESSAGE = "Network error"

private val translations = mapOf(
    "Invalid email or password" to "E-mail ou senha inválidos.",
    "Authentication is required" to "É necessário entrar para continuar.",
    "Access token is invalid or expired" to "Sua sessão expirou. Entre novamente.",
    "Refresh token is invalid or expired" to "Sua sessão expirou. Entre novamente.",
    "Biometric credentials are invalid" to
        "A credencial biométrica não é mais válida. Entre com sua senha e ative-a novamente.",
    "You do not have permission to perform this operation" to "Você não tem permissão para realizar esta operação.",
    "The operation conflicts with existing data." to "A operação conflita com dados já existentes.",
    "Account is deactivated" to "Esta conta foi desativada. Fale com o administrador.",
    "Reassign this user team before deactivating" to "Reatribua a equipe deste usuário antes de desativá-lo.",
    "You cannot deactivate your own account" to "Você não pode desativar a própria conta.",
    "Assigned manager is deactivated" to "O responsável escolhido está desativado.",
    "File exceeds maximum size of 2 MB" to "O arquivo excede o limite de 2 MB.",
    "File exceeds maximum of 5000 data rows" to "O arquivo excede o limite de 5.000 linhas de dados.",
    "File is required" to "Selecione um arquivo.",
    "Unsupported file type. Use .csv or .xlsx" to "Tipo de arquivo não suportado. Use .csv ou .xlsx.",
    NETWORK_ERROR_MESSAGE to "Não foi possível conectar ao servidor.",
)

/** User-facing (pt-BR) text for the API messages the old Expo app already translated. */
fun translateApiMessage(message: String): String = translations[message] ?: message
