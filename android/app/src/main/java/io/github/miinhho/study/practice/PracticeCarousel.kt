package io.github.miinhho.study.practice

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.snapping.SnapPosition
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PageSize
import androidx.compose.foundation.pager.PagerState
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.text
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private object CarouselLayout : PageSize, SnapPosition {
    // Each gap sits inside the content area, leaving the outer gutters for adjacent covers.
    override fun Density.calculateMainAxisPageSize(availableSpace: Int, pageSpacing: Int): Int =
        (availableSpace - 2 * pageSpacing).coerceAtLeast(1)

    // Keep the settled offset at zero even when a new recommendation moves the current card.
    override fun position(
        layoutSize: Int,
        itemSize: Int,
        beforeContentPadding: Int,
        afterContentPadding: Int,
        itemIndex: Int,
        itemCount: Int,
    ): Int {
        val alignment = when (itemIndex) {
            0 -> SnapPosition.Start
            itemCount - 1 -> SnapPosition.End
            else -> SnapPosition.Center
        }
        return alignment.position(layoutSize, itemSize, beforeContentPadding, afterContentPadding, itemIndex, itemCount)
    }
}

@Composable
internal fun PracticeCarousel(picks: List<PracticeCard>, open: (String) -> Unit) {
    val first = picks.firstOrNull() ?: return
    // A new resume target takes priority. Otherwise follow the card, even after restoration.
    key(first.takeIf { it.resume }?.id) {
        var anchor by rememberSaveable { mutableStateOf(first.id) }
        val ids = picks.map { it.id }
        // Dispose the old layout and its pending scroll together. Its page count, keys
        // and content must always refer to the same ordered set of cards.
        key(ids) {
            val pager = rememberPagerState(initialPage = ids.indexOf(anchor).coerceAtLeast(0)) { ids.size }
            LaunchedEffect(pager) {
                snapshotFlow { pager.settledPage }.collect { anchor = ids[it] }
            }
            PracticePages(picks, pager, open)
        }
    }
}

@Composable
private fun PracticePages(picks: List<PracticeCard>, pager: PagerState, open: (String) -> Unit) {
    val palette = MaterialTheme.colorScheme
    HorizontalPager(
        state = pager,
        contentPadding = PaddingValues(horizontal = 21.dp),
        pageSize = if (picks.size == 1) PageSize.Fill else CarouselLayout,
        snapPosition = CarouselLayout,
        pageSpacing = 12.dp,
        key = { picks[it].id },
    ) { index ->
        val practice = picks[index]
        Cover(practice) { open(practice.id) }
    }
    if (picks.size > 1) {
        val page = pager.currentPage
        Row(Modifier.fillMaxWidth().padding(top = 12.dp), Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally)) {
            repeat(picks.size) { index ->
                val current = index == page
                Spacer(
                    Modifier.width(if (current) 18.dp else 6.dp).height(6.dp)
                        .background(if (current) palette.primary else palette.secondaryContainer, CircleShape),
                )
            }
        }
    }
}

// Android can break a Korean heading between any two syllables. Keep each
// word together on narrow covers without altering the title read by TalkBack.
private val insideKoreanWord = Regex("(?<=[가-힣])(?=[가-힣])")

@Composable
internal fun Cover(practice: PracticeCard, open: () -> Unit) {
    val scene = practice.scene
    val (pastel, deep) = when (scene.motif) {
        CoverMotif.HOME, CoverMotif.FRIENDS -> Color(0xFFE0EADF) to Color(0xFF234F40)
        CoverMotif.COFFEE, CoverMotif.MEAL -> Color(0xFFEEE1C8) to Color(0xFF66512B)
        CoverMotif.WORK, CoverMotif.STUDY -> Color(0xFFDFE5F3) to Color(0xFF334B72)
        CoverMotif.LEISURE -> Color(0xFFEAE1F1) to Color(0xFF604576)
        CoverMotif.SERVICES -> Color(0xFFDCEBE8) to Color(0xFF315D58)
        else -> if (scene.japanese) Color(0xFFF6DFCE) to Color(0xFF6A3025) else Color(0xFFDCE9F7) to Color(0xFF17385E)
    }
    val dark = MaterialTheme.colorScheme.surface.luminance() < .5f
    val background = if (dark) lerp(MaterialTheme.colorScheme.surface, deep, .58f) else pastel
    val ink = if (dark) pastel else deep
    Surface(onClick = open, color = background, contentColor = ink, shape = RoundedCornerShape(23.dp)) {
        Box(Modifier.fillMaxWidth().heightIn(min = 192.dp)) {
            PracticeIllustration(
                scene, deep,
                Modifier.align(Alignment.BottomEnd).fillMaxWidth(.6f).offset(x = 16.dp, y = 3.dp),
            )
            Column(Modifier.fillMaxWidth(.56f).heightIn(min = 192.dp).padding(start = 20.dp, top = 20.dp, bottom = 20.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Spacer(Modifier.size(6.dp).background(ink, CircleShape))
                    Text(
                        practice.category,
                        Modifier.padding(start = 6.dp), fontSize = 11.sp, lineHeight = 15.sp,
                        fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    )
                }
                Text(
                    remember(practice.title) { practice.title.replace(insideKoreanWord, "\u2060") },
                    Modifier.padding(top = 10.dp).clearAndSetSemantics { text = AnnotatedString(practice.title) },
                    fontSize = 23.sp,
                    lineHeight = 31.sp,
                    letterSpacing = (-.45).sp,
                    fontWeight = FontWeight.Bold,
                    style = TextStyle(lineBreak = LineBreak.Heading),
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.weight(1f))
                Spacer(Modifier.height(15.dp))
                Row(
                    Modifier.background(ink, CircleShape).padding(horizontal = 13.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                ) {
                    Text(
                        if (practice.resume) "이어하기" else "시작하기",
                        color = background, fontSize = 13.sp, lineHeight = 19.sp, fontWeight = FontWeight.Bold,
                    )
                    Icon(Icons.AutoMirrored.Filled.ArrowForward, null, Modifier.size(17.dp), background)
                }
            }
        }
    }
}

@Composable
internal fun StartArrow(ink: Color, foreground: Color = MaterialTheme.colorScheme.onPrimary) {
    Box(Modifier.size(40.dp).background(ink, CircleShape), contentAlignment = Alignment.Center) {
        Icon(Icons.AutoMirrored.Filled.ArrowForward, null, Modifier.size(19.dp), foreground)
    }
}
