package io.github.miinhho.study.practice

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

internal val PracticeHeading: TextStyle
    @Composable get() = LocalTextStyle.current.copy(lineBreak = LineBreak.Heading, localeList = LocaleList(Locale("ko")))

@Composable
private fun BookmarkAction(saved: Boolean, bookmark: () -> Unit) {
    IconToggleButton(checked = saved, onCheckedChange = { bookmark() }) {
        Icon(
            if (saved) Icons.Filled.Bookmark else Icons.Outlined.BookmarkBorder,
            "실습 저장",
            Modifier.size(20.dp),
            if (saved) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
internal fun PracticeItem(
    practice: PracticeListItem,
    open: (String) -> Unit,
    bookmark: (String) -> Unit,
) {
    val palette = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button) { open(practice.id) }.padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (practice.unread) {
            Spacer(Modifier.size(6.dp).background(palette.primary, CircleShape).semantics { contentDescription = "새 실습" })
        } else {
            Spacer(Modifier.width(6.dp))
        }
        Column(Modifier.weight(1f).padding(start = 10.dp)) {
            Text(practice.title, style = PracticeHeading, fontSize = 15.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold)
            Text(
                practice.excerpt, Modifier.padding(top = 5.dp),
                fontSize = 12.sp, lineHeight = 20.sp, color = palette.onSurfaceVariant,
                style = TextStyle(localeList = LocaleList(Locale(practice.lang))),
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
        if (practice.completed) {
            Icon(Icons.Outlined.CheckCircle, "학습 완료", Modifier.size(18.dp), palette.primary)
        }
        BookmarkAction(practice.saved) { bookmark(practice.id) }
    }
    HorizontalDivider()
}

@Composable
internal fun Spotlight(
    practice: PracticeListItem,
    suggestion: SpotlightExample,
    open: () -> Unit,
    bookmark: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val palette = MaterialTheme.colorScheme
    val language = TextStyle(localeList = LocaleList(Locale(practice.lang)))
    Surface(
        onClick = open,
        modifier = modifier,
        shape = RoundedCornerShape(19.dp),
        color = palette.surfaceContainer,
    ) {
        Column(Modifier.padding(start = 18.dp, end = 6.dp, bottom = 18.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    Icons.Outlined.AutoAwesome,
                    null, Modifier.size(16.dp), palette.primary,
                )
                Text(
                    when {
                        !practice.unread -> "이어서 학습하기"
                        suggestion.related -> "관심 있는 주제의 대화"
                        else -> "가장 최근에 만든 새 실습"
                    },
                    Modifier.weight(1f).padding(start = 6.dp), color = palette.primary,
                    fontSize = 11.sp, fontWeight = FontWeight.SemiBold,
                )
                BookmarkAction(practice.saved, bookmark)
            }
            Column(Modifier.padding(end = 12.dp)) {
                Text(practice.title, style = PracticeHeading, fontSize = 20.sp, lineHeight = 28.sp, fontWeight = FontWeight.Bold)
                Text(suggestion.text, Modifier.padding(top = 7.dp), style = language, fontSize = 14.sp, lineHeight = 22.sp)
                Row(Modifier.fillMaxWidth().padding(top = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        suggestion.keyword.orEmpty(),
                        Modifier.weight(1f), color = palette.onSurfaceVariant, fontSize = 12.sp, style = language,
                    )
                    StartArrow(palette.primary)
                }
            }
        }
    }
}
