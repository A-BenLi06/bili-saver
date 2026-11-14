import json
import unittest

import acceptance


class AcceptanceTests(unittest.TestCase):
    def test_named_test_must_actually_pass(self):
        def event(action, name=None):
            return json.dumps(dict(Package="example", Action=action, Test=name))

        events = "\n".join([event("pass", "TestTask"), event("pass")])
        self.assertTrue(acceptance.passed_tests(events, "example", ["TestTask"]))
        self.assertFalse(acceptance.passed_tests(events, "example", ["TestRenamed"]))
        self.assertFalse(acceptance.passed_tests(event("pass"), "example", ["TestTask"]))
        for action in ("skip", "fail"):
            self.assertFalse(acceptance.passed_tests(events + "\n" + event(action, "TestTask"),
                                                     "example", ["TestTask"]))


if __name__ == "__main__":
    unittest.main()
