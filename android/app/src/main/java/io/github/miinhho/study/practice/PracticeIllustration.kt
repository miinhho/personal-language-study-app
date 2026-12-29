package io.github.miinhho.study.practice

import androidx.compose.foundation.Image
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.addPathNodes
import androidx.compose.ui.unit.dp

@Composable
internal fun PracticeIllustration(scene: CoverScene, ink: Color, modifier: Modifier) {
    Image(scene.illustration(ink), contentDescription = null, modifier = modifier)
}

// The artwork consists of fixed paths, independent of the activity and display density.
private val illustrations = object : LinkedHashMap<Pair<CoverScene, Color>, ImageVector>(16, .75f, true) {
    override fun removeEldestEntry(eldest: MutableMap.MutableEntry<Pair<CoverScene, Color>, ImageVector>) =
        size > CoverMotif.entries.size * 2
}

internal fun CoverScene.illustration(ink: Color) = synchronized(illustrations) {
    illustrations.getOrPut(this to ink) { vector(ink) }
}

private val paper = Color(0xFFFFF9EA)
private val gold = Color(0xFFF0AF58)
private val leaf = Color(0xFF537D66)

// Coordinates and path data are local constants. Supplied text only selects a scene.
private fun CoverScene.vector(ink: Color): ImageVector {
    val accent = Color(if (japanese) 0xFFAC4B32 else 0xFF326AA3)
    return ImageVector.Builder(motif.name, 210.dp, 185.dp, 210f, 185f).apply {
        val sun = if (japanese) Color(0xFFEAA075) else Color(0xFFEFBF75)
        fill(sun, "M93 56a41 41 0 1 0 82 0a41 41 0 1 0 -82 0")
        if (motif == CoverMotif.RAIL) {
            line(paper, 3f, "M92 53h84m-79 9h78m-72 9h66", .65f)
        } else {
            line(Color.White, 4f, "M59 35h36m-22 7h17", .84f)
        }
        if (motif != CoverMotif.RAIL && motif != CoverMotif.HOME && motif != CoverMotif.COFFEE) {
            fill(ink, "M20 145H210V185H6Z", .13f)
            fill(ink, "M52 153a69 6 0 1 0 138 0a69 6 0 1 0 -138 0", .14f)
        }
        when (motif) {
            CoverMotif.RAIL -> train(japanese)
            CoverMotif.HOME -> home()
            CoverMotif.COFFEE -> coffee()
            CoverMotif.BUS -> bus(ink, accent)
            CoverMotif.TRAVEL -> suitcase(ink, accent)
            CoverMotif.MEAL -> bowl(ink, accent)
            CoverMotif.SHOP -> bags(ink, accent)
            CoverMotif.WORK -> laptop(ink, accent)
            CoverMotif.STUDY -> book(ink, accent)
            CoverMotif.HEALTH -> medicalCase(ink, accent)
            CoverMotif.FRIENDS -> friends(ink, accent)
            CoverMotif.LEISURE -> music(ink, accent)
            CoverMotif.SERVICES -> service(ink, accent)
            CoverMotif.DIALOGUE -> conversation(ink, accent)
        }
    }.build()
}

private fun ImageVector.Builder.fill(color: Color, path: String, opacity: Float = 1f) {
    addPath(addPathNodes(path), fill = SolidColor(color), fillAlpha = opacity)
}

private fun ImageVector.Builder.line(color: Color, width: Float, path: String, opacity: Float = 1f) {
    addPath(addPathNodes(path), stroke = SolidColor(color), strokeAlpha = opacity, strokeLineWidth = width)
}

// Flat vectors adapted from the supplied 03.5 covers. Keep their view boxes independent of text scale.
private fun ImageVector.Builder.train(japanese: Boolean) {
    val deep = Color(if (japanese) 0xFF6A3025 else 0xFF17385E)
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
}

private fun ImageVector.Builder.coffee() {
    fill(Color(0xFFC3A376), "M20 140h190v45H20Z")
    addGroup(rotate = 8f, pivotX = 130f, pivotY = 100f)
    fill(Color(0xFFFFF9E9), "M83 66h78l-8 80q-30 9-62 0Z")
    fill(Color(0xFFA97750), "M86 88h72l-5 36H90Z")
    fill(Color(0xFF875C3E), "M84 59q0-10 6-10h64q6 0 6 10Z")
    fill(Color(0xFF6F4C38), "M78 70v-9q0-5 5-5h78q5 0 5 5v9Z")
    fill(Color(0xFFF2EAD8), "M111 99q9-12 20 0 3 12-10 17-14-7-10-17Z")
    clearGroup()
    fill(Color(0xFF557E68), "M64 128q-29-10-12-41 17 1 12 41Zm0 0q22-20 32-5-8 19-32 5Z")
    fill(Color(0xFFC78353), "M53 131h28l-4 25H57Z")
}

private fun ImageVector.Builder.home() {
    fill(Color(0xFF83A38A), "M15 142Q65 86 120 118T210 103V185H15Z")
    fill(Color(0xFFFFF6DF), "M65 138V79h92v59Z")
    fill(Color(0xFF4D7869), "M54 82l57-41 57 41Z")
    fill(Color(0xFF8EB2A9), "M80 95h20v24H80zm40 0h21v43h-21Z")
    fill(Color(0xFFE4C5A5), "M137 138L107 185h59Z")
    line(Color(0xFF694A38), 4f, "M170 146V71M48 145V98")
    fill(Color(0xFF558471), "M151 79a20 34 0 1 0 40 0a20 34 0 1 0 -40 0")
    fill(Color(0xFF71967A), "M32 100a16 23 0 1 0 32 0a16 23 0 1 0 -32 0")
}

private fun ImageVector.Builder.bus(ink: Color, accent: Color) {
    line(ink, 4f, "M48 143V79")
    fill(accent, "M34 74a14 14 0 1 0 28 0a14 14 0 1 0 -28 0")
    line(paper, 4f, "M40 74h16")
    fill(paper, "M69 88Q69 67 88 67H170Q186 67 186 85V140H69Z")
    fill(ink, "M76 81H179V109H76Z")
    line(paper, 3f, "M97 80v31M123 80v31M149 80v31")
    fill(accent, "M69 116H186V134H69Z")
    fill(gold, "M69 118h9v7h-9z")
    for (x in listOf(94, 163)) {
        fill(ink, "M${x - 13} 140a13 13 0 1 0 26 0a13 13 0 1 0 -26 0")
        fill(paper, "M${x - 5} 140a5 5 0 1 0 10 0a5 5 0 1 0 -10 0")
    }
}

private fun ImageVector.Builder.suitcase(ink: Color, accent: Color) {
    line(ink, 6f, "M102 86V47H132V86M84 144v10M150 144v10")
    fill(accent, "M68 89Q68 72 85 72H149Q166 72 166 89V132Q166 147 150 147H84Q68 147 68 132Z")
    line(ink, 7f, "M90 72v75M144 72v75", .7f)
    line(paper, 3f, "M130 54l15 32")
    fill(paper, "M131 86l13-9 12 4 11 21-20 11Z")
    line(accent, 3f, "M144 93l8-4M147 99l10-5")
}

private fun ImageVector.Builder.bowl(ink: Color, accent: Color) {
    line(ink, 4f, "M126 112l40-64m-35 69 50-60")
    line(paper, 4f, "M79 89q10-10 0-18t0-20M100 85q11-11 0-20t0-21")
    fill(ink, "M103 139h42v13h-42Z")
    fill(accent, "M64 102h120q-12 43-60 43T64 102Z")
    fill(paper, "M63 101a61 13 0 1 0 122 0a61 13 0 1 0 -122 0")
    fill(gold, "M73 102a51 7 0 1 0 102 0a51 7 0 1 0 -102 0")
    fill(leaf, "M104 102q-21-1-25-15 19-1 25 15t15-19q-19-2-15 19")
    line(paper, 3f, "M73 120q51 10 102 0")
}

private fun ImageVector.Builder.bags(ink: Color, accent: Color) {
    line(ink, 5f, "M82 84V62a19 19 0 0 1 38 0v22")
    fill(accent, "M67 73h68l9 72H57Z")
    fill(ink, "M67 73l9 72H57Z", .4f)
    line(ink, 4f, "M133 110V92a13 13 0 0 1 26 0v18")
    fill(paper, "M119 100h54l8 54h-70Z")
    fill(gold, "M119 100l8 54h-16Z")
    line(accent, 4f, "M137 115q11 24 23 0")
}

private fun ImageVector.Builder.laptop(ink: Color, accent: Color) {
    fill(ink, "M65 79Q65 69 75 69H166Q176 69 176 79V137H65Z")
    fill(paper, "M72 76h97v54H72Z")
    fill(accent, "M83 101h9v20h-9Zm15-13h9v33h-9Zm15 8h9v25h-9Z")
    line(ink, 3f, "M132 91h26m-26 10h18m-18 10h22", .48f)
    fill(accent, "M65 137H176L190 148H51Z")
    fill(ink, "M51 148H190L185 153H56Z")
    fill(paper, "M108 142h25l4 4h-33Z")
}

private fun ImageVector.Builder.book(ink: Color, accent: Color) {
    fill(accent, "M54 91Q85 79 119 98Q154 81 185 91V153Q155 142 119 157Q83 143 54 153Z")
    fill(paper, "M60 78Q92 74 119 92Q151 73 179 78V142Q145 136 119 150Q93 136 60 142Z")
    line(ink, 3f, "M119 92V149M70 96q19-3 38 6m-38 7q19-3 38 6m-38 7q19-3 29 3M130 104q15-7 37-7m-37 20q15-7 30-7", .44f)
    fill(gold, "M150 79l12-2v29l-6-4-6 5Z")
}

private fun ImageVector.Builder.medicalCase(ink: Color, accent: Color) {
    line(ink, 7f, "M101 85V59H141V85")
    fill(paper, "M65 93Q65 77 80 77H163Q179 77 179 93V137Q179 151 164 151H80Q65 151 65 137Z")
    fill(accent, "M113 92h17v14h14v17h-14v14h-17v-14H99v-17h14Z")
    line(ink, 4f, "M80 83h13m56 0h13", .45f)
}

private fun ImageVector.Builder.friends(ink: Color, accent: Color) {
    fill(ink, "M60 111Q56 61 88 61Q118 61 117 111Z")
    fill(Color(0xFFDDA57D), "M71 90a17 17 0 1 0 34 0a17 17 0 1 0 -34 0")
    fill(ink, "M68 92Q81 90 92 73L108 86V71H68Z")
    fill(leaf, "M48 150Q56 108 88 108Q124 108 127 150Z")
    fill(accent, "M108 150Q110 101 146 101Q182 101 187 150Z")
    fill(Color(0xFFF6C9A3), "M126 83a20 21 0 1 0 40 0a20 21 0 1 0 -40 0")
    fill(ink, "M124 80Q122 54 150 59Q178 58 163 95L153 72Q139 80 124 80Z")
    line(ink, 3f, "M88 91v4m10-4v4m35-11v4m10-4v4")
    line(paper, 4f, "M130 115l16 11 16-11")
}

private fun ImageVector.Builder.conversation(ink: Color, accent: Color) {
    fill(paper, "M54 72Q54 59 67 59h64q13 0 13 13v27q0 12-13 12H89L66 127V111Q54 111 54 99Z")
    line(ink, 4f, "M69 79h55m-55 12h35")
    fill(accent, "M100 107Q100 96 112 96h58q12 0 12 11v21q0 11-12 11v15l-21-15h-37q-12 0-12-11Z")
    for (x in listOf(119, 137, 155)) fill(paper, "M$x 118a4 4 0 1 0 8 0a4 4 0 1 0 -8 0")
}

private fun ImageVector.Builder.music(ink: Color, accent: Color) {
    fill(ink, "M56 111a37 37 0 1 0 74 0a37 37 0 1 0 -74 0")
    line(paper, 2f, "M65 111a28 28 0 1 0 56 0a28 28 0 1 0 -56 0", .5f)
    fill(accent, "M80 111a13 13 0 1 0 26 0a13 13 0 1 0 -26 0")
    fill(paper, "M90 111a3 3 0 1 0 6 0a3 3 0 1 0 -6 0")
    line(ink, 5f, "M139 112V68l31-8v42m-31-24 31-8")
    fill(accent, "M123 115a10 7 -20 1 0 20-7a10 7 -20 1 0 -20 7")
    fill(accent, "M154 105a10 7 -20 1 0 20-7a10 7 -20 1 0 -20 7")
    line(gold, 3f, "M151 49v-9m13 13 7-6")
}

private fun ImageVector.Builder.service(ink: Color, accent: Color) {
    fill(accent, "M62 109l27-14 35 13v34l-28 15-34-15Z")
    fill(paper, "M62 109l27-14 35 13-28 15Z")
    line(ink, 3f, "M96 123v34M76 102l34 14v13")
    fill(ink, "M119 82h61v43h-61Z")
    fill(paper, "M123 86h53v35h-53Z")
    line(accent, 3f, "M124 87l26 20 25-20m-51 32 17-16m34 16-17-16")
    fill(gold, "M143 73q0-13 10-13t10 13Z")
    line(ink, 3f, "M140 75h26m-13-18v-5")
}
