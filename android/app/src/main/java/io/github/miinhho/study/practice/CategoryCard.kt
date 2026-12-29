package io.github.miinhho.study.practice

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Coffee
import androidx.compose.material.icons.outlined.DirectionsBus
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.LocalHospital
import androidx.compose.material.icons.outlined.LocalPostOffice
import androidx.compose.material.icons.outlined.Luggage
import androidx.compose.material.icons.outlined.MusicNote
import androidx.compose.material.icons.outlined.People
import androidx.compose.material.icons.outlined.Restaurant
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.ShoppingBag
import androidx.compose.material.icons.outlined.Train
import androidx.compose.material.icons.outlined.WorkOutline
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

internal fun categoryIcon(name: String): ImageVector = when (CoverMotif.match(name)) {
    CoverMotif.BUS -> Icons.Outlined.DirectionsBus
    CoverMotif.RAIL -> Icons.Outlined.Train
    CoverMotif.TRAVEL -> Icons.Outlined.Luggage
    CoverMotif.COFFEE -> Icons.Outlined.Coffee
    CoverMotif.MEAL -> Icons.Outlined.Restaurant
    CoverMotif.SHOP -> Icons.Outlined.ShoppingBag
    CoverMotif.WORK -> Icons.Outlined.WorkOutline
    CoverMotif.STUDY -> Icons.Outlined.School
    CoverMotif.HEALTH -> Icons.Outlined.LocalHospital
    CoverMotif.HOME -> Icons.Outlined.Home
    CoverMotif.FRIENDS -> Icons.Outlined.People
    CoverMotif.LEISURE -> Icons.Outlined.MusicNote
    CoverMotif.SERVICES -> Icons.Outlined.LocalPostOffice
    CoverMotif.DIALOGUE -> Icons.Outlined.ChatBubbleOutline
}

@Composable
internal fun CategoryCard(name: String, count: Int, modifier: Modifier, onClick: () -> Unit) {
    val palette = MaterialTheme.colorScheme
    Surface(
        onClick = onClick,
        modifier = modifier,
        shape = RoundedCornerShape(17.dp),
        color = palette.surfaceContainerLowest,
        border = BorderStroke(1.dp, palette.outlineVariant),
    ) {
        Column(
            Modifier.heightIn(min = 76.dp).padding(horizontal = 15.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(remember(name) { categoryIcon(name) }, null, Modifier.size(23.dp), palette.primary)
                if (count > 0) {
                    Spacer(Modifier.weight(1f))
                    Spacer(Modifier.size(6.dp).background(palette.primary, CircleShape))
                    Text(
                        count.toString(),
                        Modifier.padding(start = 5.dp).clearAndSetSemantics { contentDescription = "새 실습 $count" },
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = palette.primary,
                    )
                }
            }
            Text(name, fontWeight = FontWeight.SemiBold, fontSize = 14.sp, lineHeight = 20.sp)
        }
    }
}
