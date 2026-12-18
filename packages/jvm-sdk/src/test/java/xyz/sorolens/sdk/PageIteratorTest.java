package xyz.sorolens.sdk;

import org.junit.jupiter.api.Test;

import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

class PageIteratorTest {

    @Test
    void stopsOnSelfLoopCursor() {
        AtomicInteger calls = new AtomicInteger();
        PageIterator<String> it = new PageIterator<>(cursor -> {
            calls.incrementAndGet();
            return new Page<>(List.of(), "c1", true);
        }, "c1");

        IllegalStateException ex = assertThrows(IllegalStateException.class, it::hasNext);
        assertTrue(ex.getMessage().contains("c1"));
        assertEquals(1, calls.get());
    }

    @Test
    void stopsOnTwoTokenCycle() {
        AtomicInteger calls = new AtomicInteger();
        PageIterator<String> it = new PageIterator<>(cursor -> {
            calls.incrementAndGet();
            if (cursor == null) {
                return new Page<>(List.of("a"), "c1", true);
            }
            if ("c1".equals(cursor)) {
                return new Page<>(List.of("b"), "c2", true);
            }
            return new Page<>(List.of(), "c1", true);
        });

        assertTrue(it.hasNext());
        assertEquals("a", it.next());
        assertTrue(it.hasNext());
        assertEquals("b", it.next());
        IllegalStateException ex = assertThrows(IllegalStateException.class, it::hasNext);
        assertTrue(ex.getMessage().contains("c1"));
        assertEquals(3, calls.get());
    }

    @Test
    void emptyPageFollowedByValidItemAndRepeatedHasNext() {
        AtomicInteger calls = new AtomicInteger();
        PageIterator<String> it = new PageIterator<>(cursor -> {
            calls.incrementAndGet();
            if (cursor == null) {
                return new Page<>(List.of(), "c1", true);
            }
            return new Page<>(List.of("item-1"), null, false);
        });

        assertTrue(it.hasNext());
        assertTrue(it.hasNext());
        assertEquals(2, calls.get());
        assertEquals("item-1", it.next());
        assertFalse(it.hasNext());
        assertFalse(it.hasNext());
        assertEquals(2, calls.get());
    }
}
