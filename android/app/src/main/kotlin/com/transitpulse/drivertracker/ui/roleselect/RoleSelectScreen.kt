package com.transitpulse.drivertracker.ui.roleselect

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.transitpulse.drivertracker.R

@Composable
fun RoleSelectScreen(onDriverSelected: () -> Unit, onUserSelected: () -> Unit) {
    Scaffold { innerPadding ->
        Column(
            modifier = Modifier.fillMaxSize().padding(innerPadding).padding(24.dp),
            verticalArrangement = Arrangement.Center,
        ) {
            Text(stringResource(R.string.role_select_title), style = MaterialTheme.typography.headlineMedium)
            Button(
                onClick = onDriverSelected,
                modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 32.dp),
            ) {
                Text(stringResource(R.string.role_select_driver_button))
            }
            OutlinedButton(
                onClick = onUserSelected,
                modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 16.dp),
            ) {
                Text(stringResource(R.string.role_select_user_button))
            }
        }
    }
}
