package io.github.miinhho.study.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Usage

@Composable
internal fun BaseForm(lang: String, usage: Usage?) {
    if (usage != null && usage.surface != usage.lemma) {
        Text(
            buildAnnotatedString {
                append("기본형 · ")
                withStyle(SpanStyle(localeList = LocaleList(lang))) { append(usage.lemma) }
            },
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            fontSize = 13.sp, lineHeight = 20.sp,
        )
    }
}
