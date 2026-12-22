*** Settings ***
Documentation       A project's terms of service: published, versioned, announced
...                 to its users, and accepted with an explicit tick (ADR-0030).
...                 The privacy policy works the same way.
Resource            ../../../resources/identityx/steps.resource


*** Test Cases ***
A project starts without terms
    Given a signed-in user who owns a project
    When someone reads the project's terms
    Then nothing is found

An owner publishes the first terms
    Given a signed-in user who owns a project
    When they publish the terms "Be nice to each other." as a major
    Then the terms are at version 1.0
    And the terms take effect 30 days after they are published
    And the project's terms read "Be nice to each other."

The first terms can't be a revision
    Given a signed-in user who owns a project
    When they publish the terms "Be nice to each other." as a revision
    Then the request is rejected as invalid

Publishing the same text again is refused
    Given a signed-in user who owns a project
    And the project has the terms "Be nice to each other."
    When they publish the terms "Be nice to each other." as a major
    Then the request is rejected as a conflict

A major starts a new version and the old text stays
    Given a signed-in user who owns a project
    And the project has the terms "Be nice to each other."
    When they publish the terms "Be nicer to each other." as a major
    Then the terms are at version 2.0
    And the project's terms read "Be nicer to each other."
    And version 1.0 of the terms still reads "Be nice to each other."

A revision keeps the major
    Given a signed-in user who owns a project
    And the project has the terms "Be nise to each other."
    When they publish the terms "Be nice to each other." as a revision
    Then the terms are at version 1.1

Existing users are told about new terms
    Given a signed-in user who owns a project
    And a user signed in to that project
    And the project has the terms "Be nice to each other."
    Then they are told about the new terms by email

Signing up requires accepting the terms
    Given a signed-in user who owns a project
    And the project has the terms "Be nice to each other."
    And a visitor with a strong password
    When they sign up to the project without accepting the terms
    Then the request is rejected as invalid

Declining the terms is not accepting them
    Given a signed-in user who owns a project
    And the project has the terms "Be nice to each other."
    And a visitor with a strong password
    When they sign up to the project declining the terms
    Then the request is rejected as invalid

Accepting the terms lets a visitor sign up
    Given a signed-in user who owns a project
    And the project has the terms "Be nice to each other."
    And a visitor with a strong password
    When they sign up to the project accepting version 1.0 of the terms
    Then the registration is accepted
    And their acceptance of version 1.0 is on record from sign_up

Terms that were replaced can't be accepted
    Given a signed-in user who owns a project
    And the project has the terms "Be nice to each other."
    And the project has the terms "Be nicer to each other."
    And a visitor with a strong password
    When they sign up to the project accepting version 1.0 of the terms
    Then the request is rejected as a conflict

An older revision is recorded as it was shown
    Given a signed-in user who owns a project
    And the project has the terms "Be nise to each other."
    And the project revised the terms to "Be nice to each other."
    And a visitor with a strong password
    When they sign up to the project accepting version 1.0 of the terms
    Then the registration is accepted
    And their acceptance of version 1.0 is on record from sign_up

Accepting the same terms twice records one acceptance
    Given a signed-in user who owns a project
    And a user signed in to that project
    And the project has the terms "Be nice to each other."
    When they accept version 1.0 of the terms
    And they accept version 1.0 of the terms
    Then the request succeeds
    And their acceptance of version 1.0 is on record from signed_in

Project users cannot read who accepted
    Given a signed-in user who owns a project
    And a user signed in to that project
    And the project has the terms "Be nice to each other."
    When they read the terms acceptances
    Then the request is forbidden
