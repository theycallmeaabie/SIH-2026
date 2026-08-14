package com.transitpulse.drivertracker.ui.login

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.compose.ui.res.stringResource
import com.transitpulse.drivertracker.R

data class LoginCallbacks(
    val onServerUrlChange: (String) -> Unit,
    val onEmailChange: (String) -> Unit,
    val onPasswordChange: (String) -> Unit,
    val onLogin: () -> Unit,
)

@Composable
fun LoginScreen(onLoggedIn: () -> Unit, viewModel: LoginViewModel = hiltViewModel()) {
    val state by viewModel.uiState.collectAsState()
    LoginScreenContent(
        state = state,
        callbacks = LoginCallbacks(
            onServerUrlChange = viewModel::onServerUrlChange,
            onEmailChange = viewModel::onEmailChange,
            onPasswordChange = viewModel::onPasswordChange,
            onLogin = { viewModel.onLogin(onLoggedIn) },
        ),
    )
}

@Composable
fun LoginScreenContent(state: LoginUiState, callbacks: LoginCallbacks) {
    Scaffold { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(24.dp)
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.Center,
        ) {
            Text(stringResource(R.string.login_title), style = MaterialTheme.typography.headlineMedium)

            OutlinedTextField(
                value = state.serverUrl,
                onValueChange = callbacks.onServerUrlChange,
                label = { Text(stringResource(R.string.login_server_url_label)) },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                modifier = Modifier.fillMaxWidth().padding(top = 16.dp),
            )
            OutlinedTextField(
                value = state.email,
                onValueChange = callbacks.onEmailChange,
                label = { Text(stringResource(R.string.login_email_label)) },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
            )
            OutlinedTextField(
                value = state.password,
                onValueChange = callbacks.onPasswordChange,
                label = { Text(stringResource(R.string.login_password_label)) },
                visualTransformation = PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
            )

            state.error?.let { error ->
                val message = when (error) {
                    LoginError.INVALID_CREDENTIALS -> stringResource(R.string.login_error_invalid_credentials)
                    LoginError.NETWORK -> stringResource(R.string.login_error_network)
                    LoginError.OTHER -> stringResource(R.string.login_error_other)
                }
                Text(
                    text = message,
                    color = MaterialTheme.colorScheme.error,
                    modifier = Modifier.padding(top = 12.dp),
                )
            }

            Button(
                onClick = callbacks.onLogin,
                enabled = !state.loading,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 64.dp)
                    .padding(top = 24.dp),
            ) {
                if (state.loading) {
                    CircularProgressIndicator(modifier = Modifier.heightIn(max = 24.dp))
                } else {
                    Text(stringResource(R.string.login_button))
                }
            }
        }
    }
}
