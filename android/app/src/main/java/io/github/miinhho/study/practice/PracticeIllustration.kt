package io.github.miinhho.study

import androidx.compose.foundation.Image
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.unit.dp

@Composable
internal fun PracticeIllustration(category: String, japanese: Boolean, modifier: Modifier) {
    val illustration = remember(category, japanese) {
        when (category) {
            "여행·이동", "업무" -> train(japanese)
            "카페·식당", "쇼핑" -> coffee()
            else -> home()
        }
    }
    Image(illustration, contentDescription = null, modifier = modifier)
}

private fun ImageVector.Builder.fill(color: Color, path: String, opacity: Float = 1f) {
    addPath(addPathNodes(path), fill = SolidColor(color), fillAlpha = opacity)
}

private fun ImageVector.Builder.line(color: Color, width: Float, path: String, opacity: Float = 1f) {
    addPath(addPathNodes(path), stroke = SolidColor(color), strokeAlpha = opacity, strokeLineWidth = width)
}

// Flat vectors adapted from the supplied 03.5 covers. Keep their view boxes independent of text scale.
private fun train(japanese: Boolean): ImageVector {
    val deep = Color(if (japanese) 0xFF6A3025 else 0xFF17385E)
    val paper = Color(0xFFF9F4E9)
    return ImageVector.Builder("Train", 220.dp, 190.dp, 220f, 190f).apply {
        fill(Color(if (japanese) 0xFFEAA075 else 0xFFEFBF75), "M113 54a41 41 0 1 0 82 0a41 41 0 1 0 -82 0")
        fill(Color(if (japanese) 0xFFD49172 else 0xFF759CCC), "M15 134L60 87 79 105 129 74 176 97 220 64V190H0Z", .4f)
        fill(deep, "M141 112V47h30v65M181 117V72h25v45M74 124V81h26v43", .16f)
        fill(deep, "M28 143h192v47H28z", .2f)
        line(deep, 3f, "M89 138L38 190m58-52l-29 52m65-54l21 54m-10-55l39 55", .6f)
        line(deep, 2.4f, "M61 31v107m0-95h145M191 30v108M51 31h22m108 0h22", .52f)
        line(deep, 1.4f, "M76 44q57 18 115 0", .55f)
        fill(paper, "M92 70q0-11 14-11h54q14 0 14 11v62q0 10-12 10h-58q-12 0-12-10Z")
        fill(deep, "M107 72h52q7 0 7 7v23q0 7-7 7h-52q-7 0-7-7V79q0-7 7-7Z")
        line(paper, 3f, "M133 72v37")
        line(Color.White, 3f, "M105 86l11-9m-7 18l20-17m11 10l10-10", .23f)
        fill(Color(if (japanese) 0xFFA3422C else 0xFF245894), "M92 114h82v10H92Z")
        fill(deep, "M120 63h26a2.5 2.5 0 0 1 0 5h-26a2.5 2.5 0 0 1 0-5")
        fill(Color(0xFFE4A65A), "M103 131a4 4 0 1 0 8 0a4 4 0 1 0 -8 0M155 131a4 4 0 1 0 8 0a4 4 0 1 0 -8 0")
        line(deep, 3f, "M103 142v7h11v-7m39 0v7h11v-7")
    }.build()
}

private fun coffee() = ImageVector.Builder("Coffee", 200.dp, 180.dp, 200f, 180f).apply {
    fill(Color(0xFFEDB96F), "M87 58a44 44 0 1 0 88 0a44 44 0 1 0 -88 0")
    fill(Color(0xFFC3A376), "M20 140h180v40H20Z")
    addGroup(rotate = 8f, pivotX = 130f, pivotY = 100f)
    fill(Color(0xFFFFF9E9), "M83 66h78l-8 80q-30 9-62 0Z")
    fill(Color(0xFFA97750), "M86 88h72l-5 36H90Z")
    fill(Color(0xFF875C3E), "M84 59q0-10 6-10h64q6 0 6 10Z")
    fill(Color(0xFF6F4C38), "M78 70v-9q0-5 5-5h78q5 0 5 5v9Z")
    fill(Color(0xFFF2EAD8), "M111 99q9-12 20 0 3 12-10 17-14-7-10-17Z")
    clearGroup()
    fill(Color(0xFF557E68), "M64 128q-29-10-12-41 17 1 12 41Zm0 0q22-20 32-5-8 19-32 5Z")
    fill(Color(0xFFC78353), "M53 131h28l-4 25H57Z")
}.build()

private fun home() = ImageVector.Builder("Home", 200.dp, 180.dp, 200f, 180f).apply {
    fill(Color(0xFFEABA79), "M99 52a40 40 0 1 0 80 0a40 40 0 1 0 -80 0")
    fill(Color(0xFF83A38A), "M15 142Q65 86 120 118T200 103V180H15Z")
    fill(Color(0xFFFFF6DF), "M65 138V79h92v59Z")
    fill(Color(0xFF4D7869), "M54 82l57-41 57 41Z")
    fill(Color(0xFF8EB2A9), "M80 95h20v24H80zm40 0h21v43h-21Z")
    fill(Color(0xFFE4C5A5), "M137 138L107 180h59Z")
    line(Color(0xFF694A38), 4f, "M170 146V71M48 145V98")
    fill(Color(0xFF558471), "M151 79a20 34 0 1 0 40 0a20 34 0 1 0 -40 0")
    fill(Color(0xFF71967A), "M32 100a16 23 0 1 0 32 0a16 23 0 1 0 -32 0")
    line(Color.White, 4f, "M32 47h39m-25 7h31")
}.build()
