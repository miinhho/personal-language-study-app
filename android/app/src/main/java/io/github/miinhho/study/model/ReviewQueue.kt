package io.github.miinhho.study.model

// A fresh Room memory uses zero for "due immediately". It became
// reviewable at collection, so it mustn't jump ahead of overdue cards.
internal fun reviewAt(collectedAt: Long, due: Long?): Long = maxOf(collectedAt, due ?: collectedAt)
internal val Word.reviewAt: Long get() = reviewAt(collectedAt, memory?.due)
