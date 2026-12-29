package io.github.miinhho.study.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Usage

@Composable
fun WordExample(lang: String, line: Line, usage: Usage) {
    val emphasis = SpanStyle(color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Bold)
    val text = buildAnnotatedString {
        append(line.text)
        if (usage.start >= 0 && usage.start < usage.end && usage.end <= line.text.length &&
            line.text.substring(usage.start, usage.end) == usage.surface
        ) {
            addStyle(emphasis, usage.start, usage.end)
        }
    }
    Column(
        Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(15.dp))
            .padding(17.dp),
    ) {
        Text(
            text, fontSize = 16.sp, lineHeight = 27.sp,
            style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(lang))),
        )
        Text(
            if (usage.sense.startsWith("manual:")) "문장 뜻 · ${line.translation}" else line.translation,
            Modifier.padding(top = 7.dp),
            fontSize = 13.sp, lineHeight = 20.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}
